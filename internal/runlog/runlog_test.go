package runlog

import (
	"slices"
	"testing"
)

func TestProgresso(t *testing.T) {
	for line, want := range map[string]bool{
		"-": true, `\`: true, "  |  ": true, "/": true,
		"  ██████████▒▒▒▒▒▒▒▒  10.0 MB / 50.0 MB": true,
		"Found Git [Git.Git] Version 2.47.0":      false,
		"Successfully installed":                  false,
		"a":                                       false,
	} {
		if got := progresso(line); got != want {
			t.Errorf("progresso(%q) = %v", line, got)
		}
	}
}

// saida passa os pedaços pelo OutputWriter (um Write por pedaço) e devolve
// as linhas que chegariam à tela.
func saida(pedacos ...string) []string {
	l, _ := New("", "t")
	var got []string
	l.SetSink(func(e Entry) { got = append(got, e.Text) })
	w := l.OutputWriter()
	for _, p := range pedacos {
		w.Write([]byte(p))
	}
	w.Close()
	return got
}

func TestOutputWriterFiltraProgresso(t *testing.T) {
	got := saida("Baixando\n-\r\\\r|\r  ████▒▒  1 MB / 2 MB\rInstalado\n")
	if !slices.Equal(got, []string{"Baixando", "Instalado"}) {
		t.Errorf("got = %q", got)
	}
}

// Saída real do "oh-my-posh font install": quadros redesenhados com
// \r + ESC[2K, OSC 7501 de progresso e cursor escondido/mostrado.
func TestOutputWriterOhMyPoshFont(t *testing.T) {
	got := saida(
		"\x1b]7501;state=working:app=oh-my-posh:msg=UmVzb2x2aW5nIGZvbnQ=\x1b\\\x1b[?25l\r\x1b[2K⠙ Resolving font\r\x1b[2K⠹ Resolving font\r\x1b[2K\x1b[?25h",
		"\x1b]7501;state=working:app=oh-my-posh:progress=0:msg=RG93bmxvYWRpbmc=\x1b\\\r\x1b[2KDownloading CascadiaCode ░░░░░░   0%\r",
		"\x1b[2KDownloading CascadiaCode ██░░░░   2%\r\x1b[2K⠼ Installing CascadiaCode\r\x1b[2K⠴ Installing CascadiaCode\r",
		"\x1b]7501;state=done:app=oh-my-posh:msg=SW5zdGFsbGVk\x1b\\\r\x1b[2KInstalled CascadiaCode 🚀\n\nThe following font families are now available for configuration:\n\n  • CaskaydiaCove NF\n",
	)
	want := []string{
		"Installed CascadiaCode 🚀",
		"The following font families are now available for configuration:",
		"  • CaskaydiaCove NF",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got = %q", got)
	}
}

func TestOutputWriterFinsDeLinha(t *testing.T) {
	for _, tc := range []struct {
		nome    string
		pedacos []string
		want    []string
	}{
		{"CRLF", []string{"um\r\ndois\r\n"}, []string{"um", "dois"}},
		{"CR CR LF", []string{"um\r\r\ndois\n"}, []string{"um", "dois"}},
		{"CRLF dividido entre Writes", []string{"um\r", "\ndois\r", "\r\n"}, []string{"um", "dois"}},
		{"quadro dividido entre Writes", []string{"10%\r", "20%\r", "pronto\n"}, []string{"pronto"}},
		{"termina sem quebra", []string{"um\nfinal"}, []string{"um", "final"}},
		{"termina em CR", []string{"um\nfinal\r"}, []string{"um", "final"}},
		{"cor removida", []string{"\x1b[32mok\x1b[0m\n"}, []string{"ok"}},
	} {
		if got := saida(tc.pedacos...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got = %q, quero %q", tc.nome, got, tc.want)
		}
	}
}
