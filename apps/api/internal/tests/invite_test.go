package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokens(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	salt, err := newSalt()
	require.NoError(t, err)
	require.Len(t, salt, saltBytes)

	token := deriveToken(key, salt)
	assert.Len(t, token, tokenLen)
	assert.True(t, wellFormedToken(token))
	assert.Equal(t, token, deriveToken(key, salt), "the server can rebuild a link")
	assert.NotEqual(t, token, deriveToken([]byte(strings.Repeat("x", 32)), salt), "another key, another token")

	other, err := newSalt()
	require.NoError(t, err)
	assert.NotEqual(t, token, deriveToken(key, other), "each salt gives its own token")
	assert.Len(t, hashToken(token), 32)
	assert.NotContains(t, string(hashToken(token)), token)

	assert.False(t, wellFormedToken("short"))
	assert.False(t, wellFormedToken(strings.Repeat("!", tokenLen)))
}

func TestParsePasted(t *testing.T) {
	var rs recipients
	parsePasted("ann@example.com, BOB@Example.com;carol@example.com\n"+
		"dan@example.com eve@example.com\r\n"+
		"Frank Lee <frank@example.com>; not-an-email, ann@example.com\n\n  ", &rs)
	emails := make([]string, len(rs.list))
	for i, r := range rs.list {
		emails[i] = r.Email
	}
	assert.Equal(t, []string{
		"ann@example.com", "bob@example.com", "carol@example.com",
		"dan@example.com", "eve@example.com", "frank@example.com",
	}, emails)
	assert.Equal(t, "Frank Lee", rs.list[5].Name)
	assert.Equal(t, []Skipped{
		{Email: "not-an-email", Reason: reasonInvalid},
		{Email: "ann@example.com", Reason: reasonDuplicate},
	}, rs.skipped)
}

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Ann@Example.COM":                   "ann@example.com",
		"first.last+tag@ex.io":              "first.last+tag@ex.io",
		"a@b":                               "",
		"@example.com":                      "",
		"ann@.example.com":                  "",
		"ann@example.":                      "",
		"ann example@x.com":                 "",
		"<ann@example.com>":                 "",
		strings.Repeat("a", 250) + "@x.com": "",
	} {
		got, ok := normalizeEmail(in)
		assert.Equal(t, want, got, in)
		assert.Equal(t, want != "", ok, in)
	}
}

func TestParseCSV(t *testing.T) {
	t.Run("header with name, any column order, BOM", func(t *testing.T) {
		var rs recipients
		err := parseCSV("\uFEFFName,Email Address,Team\n\"Lee, Ann\",ann@example.com,x\nBob,bob@example.com,y\n,,\n", &rs)
		require.NoError(t, err)
		assert.Equal(t, []recipient{{Email: "ann@example.com", Name: "Lee, Ann"}, {Email: "bob@example.com", Name: "Bob"}}, rs.list)
	})
	t.Run("no header: email then name", func(t *testing.T) {
		var rs recipients
		require.NoError(t, parseCSV("ann@example.com,Ann\nbob@example.com\n", &rs))
		assert.Equal(t, []recipient{{Email: "ann@example.com", Name: "Ann"}, {Email: "bob@example.com"}}, rs.list)
	})
	t.Run("semicolon separated", func(t *testing.T) {
		var rs recipients
		require.NoError(t, parseCSV("email;name\nann@example.com;Ann\n", &rs))
		assert.Equal(t, []recipient{{Email: "ann@example.com", Name: "Ann"}}, rs.list)
	})
	t.Run("broken quoting is an error with its line", func(t *testing.T) {
		var rs recipients
		err := parseCSV("email\n\"ann@example.com\n", &rs)
		assert.ErrorContains(t, err, "line")
	})
}

func TestComputeStatus(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, StatusDraft, computeStatus("draft", now.Add(-time.Hour), now), "a draft never closes")
	assert.Equal(t, StatusOpen, computeStatus("open", now.Add(time.Second), now))
	assert.Equal(t, StatusClosed, computeStatus("open", now, now), "closed at the deadline itself")
	assert.Equal(t, StatusClosed, computeStatus("open", now.Add(-time.Second), now))
}

func TestInvitationEmail(t *testing.T) {
	deadline := time.Date(2026, 12, 18, 17, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	msg, err := invitationEmail(
		Candidate{Email: "ann@example.com", Name: "Ann <script>"},
		Test{Name: "Backend & APIs", DeadlineAt: deadline},
		"https://assess.example.com/t/abc",
	)
	require.NoError(t, err)
	assert.Equal(t, "ann@example.com", msg.To)
	assert.Equal(t, "Invitation: Backend & APIs", msg.Subject)
	assert.Contains(t, msg.Text, "Hello Ann <script>,")
	assert.Contains(t, msg.Text, `"Backend & APIs"`)
	assert.Contains(t, msg.Text, "https://assess.example.com/t/abc")
	assert.Contains(t, msg.Text, "Friday, 18 December 2026 at 10:00 UTC", "deadline in UTC")
	assert.Contains(t, msg.HTML, `href="https://assess.example.com/t/abc"`)
	assert.Contains(t, msg.HTML, "Backend &amp; APIs")
	assert.NotContains(t, msg.HTML, "<script>", "names are escaped")

	msg, err = invitationEmail(Candidate{Email: "bob@example.com"}, Test{Name: "T", DeadlineAt: deadline}, "l")
	require.NoError(t, err)
	assert.Contains(t, msg.Text, "Hello there,")
}
