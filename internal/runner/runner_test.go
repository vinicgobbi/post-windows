package runner

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestPSArgsEncodedCommand(t *testing.T) {
	args := psArgs(`Write-Host "olá"`)
	if args[len(args)-2] != "-EncodedCommand" {
		t.Fatalf("args = %v", args)
	}
	raw, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if err != nil || len(raw)%2 != 0 {
		t.Fatal(err)
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	script := string(utf16.Decode(u))
	if !strings.HasPrefix(script, psPrelude) || !strings.HasSuffix(script, `Write-Host "olá"`) {
		t.Errorf("script = %q", script)
	}
}

func TestPSQuote(t *testing.T) {
	if got := PSQuote(`C:\Users\D'Ávila`); got != `'C:\Users\D''Ávila'` {
		t.Errorf("PSQuote = %s", got)
	}
}

func TestCodigoComSinal(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{0, 0},
		{1, 1},
		{-1, -1},
		{2316632107, -1978335189}, // 0x8A15002B como o exec devolve no Windows
		{-1978335189, -1978335189},
		{2148468742, -2146498554}, // 0x800F0806 (DISM)
	} {
		if got := codigoComSinal(tc.in); got != tc.want {
			t.Errorf("codigoComSinal(%d) = %d, quero %d", tc.in, got, tc.want)
		}
	}
}

func TestDescribeMultilinha(t *testing.T) {
	got := describe("powershell", []string{"-c", "a\n  # comentário\n b\n"})
	if got != "powershell -c 'a; b'" {
		t.Errorf("describe = %q", got)
	}
}
