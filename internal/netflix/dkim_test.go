package netflix

import "testing"

func TestPassesDKIM(t *testing.T) {
	const pass = "mx.example.com; spf=pass smtp.mailfrom=a@netflix.com; dkim=pass (2048-bit key) header.d=account.netflix.com"
	const fail = "mx.example.com; dkim=fail header.d=netflix.com"

	tests := []struct {
		name    string
		results []string
		want    bool
	}{
		{"valid", []string{pass}, true},
		{"header.i", []string{"mx.example.com 1; dkim=pass header.i=@netflix.com"}, true},
		{"other domain", []string{"mx.example.com; dkim=pass header.d=evil.example"}, false},
		{"lookalike", []string{"mx.example.com; dkim=pass header.d=evilnetflix.com"}, false},
		{"other server", []string{"evil.example; dkim=pass header.d=netflix.com"}, false},
		{"forged below the real one", []string{fail, pass}, false},
		{"no header", nil, false},
	}
	for _, tt := range tests {
		if got := passesDKIM(tt.results, "mx.example.com"); got != tt.want {
			t.Errorf("%s: passesDKIM = %t, want %t", tt.name, got, tt.want)
		}
	}
}
