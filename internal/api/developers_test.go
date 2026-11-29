package api

import (
	"strings"
	"testing"
)

func TestAppEmails(t *testing.T) {
	m, err := SuspendedAppEmail("https://tethr.tv", "dev@example.com", "Test Player", "pulling public lists in bulk.")
	if err != nil || m.To != "dev@example.com" || m.Subject != "We’ve suspended your app" || !strings.Contains(m.Text, "developer terms: pulling public lists in bulk. People") || !strings.Contains(m.HTML, "https://tethr.tv/developer-terms") {
		t.Errorf("suspended email = %+v, %v", m, err)
	}
	m, err = RestoredAppEmail("https://tethr.tv", "dev@example.com", "Test Player")
	if err != nil || m.Subject != "Your app can connect again" || !strings.Contains(m.Text, "lifted the suspension on Test Player") || !strings.Contains(m.HTML, "https://tethr.tv/developers") {
		t.Errorf("restored email = %+v, %v", m, err)
	}
}
