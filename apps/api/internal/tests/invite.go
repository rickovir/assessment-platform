package tests

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"unicode"
)

// ---------- tokens ----------

// A link's token is HMAC-SHA-256(INVITATION_KEY, tokenContext || salt),
// base64url without padding (43 characters). The salt is 16 random bytes
// per invitation, so tokens are unpredictable; only the salt and the
// token's SHA-256 are stored, so a copy of the database cannot rebuild a
// link, while the server (which holds the key) can, for copy and resend.
const (
	saltBytes    = 16
	tokenLen     = 43 // base64url of 32 bytes, no padding
	tokenContext = "m4-invitation-token:"
)

func newSalt() ([]byte, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("random salt: %w", err)
	}
	return salt, nil
}

func deriveToken(key, salt []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(tokenContext))
	mac.Write(salt)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// wellFormedToken reports whether s can be a token at all, so lookups skip
// the database for junk.
func wellFormedToken(s string) bool {
	if len(s) != tokenLen {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil
}

// ---------- recipients ----------

// MaxInvitesPerRequest caps one POST /tests/:id/invitations.
const MaxInvitesPerRequest = 500

// Reasons an address is skipped.
const (
	reasonInvalid   = "not a valid email address"
	reasonDuplicate = "listed more than once"
	reasonInvited   = "already invited to this test"
)

// recipient is one parsed address, lower-cased, with an optional name.
type recipient struct {
	Email string
	Name  string
}

// recipients collects parsed addresses in input order and skips invalid
// and repeated ones.
type recipients struct {
	list    []recipient
	skipped []Skipped
	seen    map[string]bool
}

func (rs *recipients) add(raw, name string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	email, ok := normalizeEmail(raw)
	if !ok {
		rs.skipped = append(rs.skipped, Skipped{Email: raw, Reason: reasonInvalid})
		return
	}
	if rs.seen[email] {
		rs.skipped = append(rs.skipped, Skipped{Email: email, Reason: reasonDuplicate})
		return
	}
	if rs.seen == nil {
		rs.seen = map[string]bool{}
	}
	rs.seen[email] = true
	rs.list = append(rs.list, recipient{Email: email, Name: cleanName(name)})
}

// normalizeEmail accepts a bare address with a dotted domain and returns it
// trimmed and lower-cased.
func normalizeEmail(s string) (string, bool) {
	if len(s) > 254 || strings.ContainsAny(s, " <>\"") {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", false
	}
	at := strings.LastIndexByte(s, '@')
	domain := s[at+1:]
	if at < 1 || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", false
	}
	return strings.ToLower(s), true
}

func cleanName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// parsePasted reads addresses separated by commas, semicolons, spaces or
// new lines. "Ann Lee <ann@example.com>" entries (as copied from a mail
// client) keep the name.
func parsePasted(text string, rs *recipients) {
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "<") {
			if a, err := mail.ParseAddress(part); err == nil {
				rs.add(a.Address, a.Name)
				continue
			}
		}
		for _, word := range strings.FieldsFunc(part, unicode.IsSpace) {
			rs.add(word, "")
		}
	}
}

// parseCSV reads a CSV file. With a header row, the column named email
// (or e-mail, email address) holds the address and a column named name
// (or full name) the name. Without one, the first column is the address
// and the second, if any, the name.
func parseCSV(text string, rs *recipients) error {
	text = strings.TrimPrefix(text, "\uFEFF")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	if !strings.Contains(text, ",") && strings.Contains(text, ";") {
		r.Comma = ';' // spreadsheets in some locales export with semicolons
	}
	emailCol, nameCol, first := 0, 1, true
	for line := 1; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		if first {
			first = false
			if e, n, ok := csvHeader(rec); ok {
				emailCol, nameCol = e, n
				continue
			}
		}
		if emailCol >= len(rec) {
			continue
		}
		name := ""
		if nameCol >= 0 && nameCol < len(rec) {
			name = rec[nameCol]
		}
		rs.add(rec[emailCol], name)
	}
}

func csvHeader(rec []string) (emailCol, nameCol int, ok bool) {
	emailCol, nameCol = -1, -1
	for i, h := range rec {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "email", "e-mail", "email address", "e-mail address", "mail":
			if emailCol < 0 {
				emailCol = i
			}
		case "name", "full name", "fullname", "candidate", "candidate name":
			if nameCol < 0 {
				nameCol = i
			}
		}
	}
	return emailCol, nameCol, emailCol >= 0
}
