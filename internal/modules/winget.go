package modules

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/vinicgobbi/post-windows/internal/config"
	"github.com/vinicgobbi/post-windows/internal/winpath"
)

// Códigos de saída do winget (doc/windows/package-manager/winget/returnCodes.md).
const (
	wingetUpdateNotApplicable   = -1978335189 // 0x8A15002B: já instalado, sem atualização
	wingetPackageAlreadyInstall = -1978335135 // 0x8A150061
	wingetInstallAlreadyInstall = -1978334963 // 0x8A15010D: outra versão já instalada
	wingetRebootToFinish        = -1978334967 // 0x8A150109: reinicie para concluir
	wingetRebootInitiated       = -1978334965 // 0x8A15010B
	// 0x8A15007D: "not permitted from an administrator context on packages
	// installed within the user scope". Desde o winget 1.30, o winget
	// elevado recusa pacotes portáteis/zip (mise, PHP, Claude Code, WinBox),
	// que instalam no escopo do usuário.
	wingetAdminEscopoUsuario = -1978335107
	// 0x80004004 (E_ABORT): o winget foi encerrado no meio, o que acontece
	// quando o App Installer se atualiza sozinho durante a execução.
	wingetAbortado = -2147467260
)

// tentativasWinget e esperaWinget limitam a espera pelo App Installer
// quando ele se atualiza no meio da execução (o winget em andamento é
// encerrado e os próximos nem iniciam até o update terminar).
const (
	tentativasWinget = 3
	esperaWinget     = 30 * time.Second
)

// wingetCache é a lista de pacotes instalados, montada uma vez só (cada
// "winget list" custa alguns segundos de sincronização de fonte).
type wingetCache struct {
	ids map[string]bool
	ok  bool // a lista foi lida (senão, cada checagem pergunta ao winget)
}

func (c *Ctx) instalados() *wingetCache {
	if c.winget != nil {
		return c.winget
	}
	c.winget = &wingetCache{ids: map[string]bool{}}
	// "winget export" é a única saída do winget legível por máquina (a
	// tabela do "winget list" trunca IDs longos com "…").
	arq := c.Temp("winget-export.json")
	c.Output("winget", "export", "-o", arq, "--accept-source-agreements")
	// O arquivo fica no WorkDir, apagado no final da execução.
	if data, err := c.ReadFile(arq); err == nil {
		if ids, err := parseWingetExport(data); err == nil {
			for _, id := range ids {
				c.winget.ids[strings.ToLower(id)] = true
			}
			c.winget.ok = true
		}
	}
	return c.winget
}

func parseWingetExport(data []byte) ([]string, error) {
	var exp struct {
		Sources []struct {
			Packages []struct{ PackageIdentifier string }
		}
	}
	// O winget grava o JSON com BOM.
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	if err := json.Unmarshal(data, &exp); err != nil {
		return nil, err
	}
	var ids []string
	for _, s := range exp.Sources {
		for _, p := range s.Packages {
			ids = append(ids, p.PackageIdentifier)
		}
	}
	return ids, nil
}

func (c *Ctx) wingetInstalado(id string) bool {
	cache := c.instalados()
	if cache.ids[strings.ToLower(id)] {
		return true
	}
	if cache.ok {
		return false
	}
	return c.Probe("winget", "list", "--id", id, "-e", "--accept-source-agreements")
}

// installApp instala um app pelo winget (ou, se falhar, pelo Chocolatey,
// quando o app tem Choco). Falha de instalação vira aviso, não erro: um app
// que não instala não deve impedir os outros do módulo. Só devolve erro em
// cancelamento.
func (c *Ctx) installApp(app config.App) error {
	if app.ID == "" {
		return c.chocoInstall(app.Choco, app.Nome)
	}
	if c.wingetInstalado(app.ID) {
		c.Log.Successf("%s já está instalado.", app.Nome)
		return nil
	}

	c.Log.Infof("Instalando %s...", app.Nome)
	args := []string{"install", "--id", app.ID, "-e", "--silent",
		"--accept-source-agreements", "--accept-package-agreements", "--disable-interactivity"}
	if app.Source != "" {
		args = append(args, "--source", app.Source)
	}
	args = append(args, app.Args...)

	code, err := c.rodarWinget(app.UserScope, args)
	for i := 1; i < tentativasWinget && (err != nil || code == wingetAbortado) && c.Ctx.Err() == nil; i++ {
		c.Log.Infof("O winget foi interrompido ou não iniciou (o App Installer pode estar se atualizando); tentando %s de novo em %s...",
			app.Nome, esperaWinget)
		select {
		case <-c.Ctx.Done():
		case <-time.After(esperaWinget):
		}
		if c.Ctx.Err() == nil {
			code, err = c.rodarWinget(app.UserScope, args)
		}
	}
	if err == nil && code == wingetAdminEscopoUsuario && !app.UserScope {
		c.Log.Infof("O winget recusou instalar %s como Administrador (pacote do escopo do usuário); tentando sem elevação...", app.Nome)
		code, err = c.rodarWinget(true, args)
	}
	if err != nil && c.Ctx.Err() != nil {
		return c.Ctx.Err()
	}

	switch {
	case err != nil:
		c.Log.Warnf("Não consegui executar o winget para %s: %v", app.Nome, err)
	case code == 0:
		c.Log.Successf("%s instalado.", app.Nome)
	case code == wingetUpdateNotApplicable || code == wingetPackageAlreadyInstall || code == wingetInstallAlreadyInstall:
		c.Log.Successf("%s já está instalado.", app.Nome)
	case code == wingetRebootToFinish || code == wingetRebootInitiated:
		c.Log.Warnf("%s instalado: reinicie o Windows para concluir a instalação.", app.Nome)
	default:
		c.Log.Warnf("winget não conseguiu instalar %s (código 0x%08X).", app.Nome, uint32(int32(code)))
		if app.Choco != "" {
			return c.chocoInstall(app.Choco, app.Nome)
		}
		return nil
	}
	if err == nil {
		c.winget.ids[strings.ToLower(app.ID)] = true
		c.RefreshPath()
	}
	return nil
}

// rodarWinget executa o winget com args, sem elevação quando semElevacao.
func (c *Ctx) rodarWinget(semElevacao bool, args []string) (int, error) {
	if semElevacao {
		return c.Deelevated(wingetExe(c), args...)
	}
	return c.ExitCode("winget", args...)
}

func (c *Ctx) installApps(apps []config.App) error {
	for _, a := range apps {
		if err := c.installApp(a); err != nil {
			return err
		}
	}
	return nil
}

// wingetExe resolve o caminho real do winget.exe. "winget" não é um .exe de
// verdade no PATH: é um App Execution Alias (em %LOCALAPPDATA%\Microsoft\
// WindowsApps) que só é resolvido quando o processo nasce pelo shell — uma
// tarefa agendada (usada por Deelevated) recebe ERROR_FILE_NOT_FOUND
// (0x80070002) ao chamar "winget" pelo nome.
func wingetExe(c *Ctx) string {
	if p, err := c.PSOutput(`(Get-AppxPackage -Name Microsoft.DesktopAppInstaller | Select-Object -First 1).InstallLocation`); err == nil && p != "" {
		exe := winpath.Join(p, "winget.exe")
		if c.FileExists(exe) {
			return exe
		}
	}
	return "winget"
}

// ensureChocolatey instala o Chocolatey só na primeira vez que algum app
// precisar dele.
func (c *Ctx) ensureChocolatey() error {
	if c.choco || c.Exists("choco") {
		c.choco = true
		return nil
	}
	c.Log.Infof("Instalando o Chocolatey (fallback para apps fora do winget)...")
	err := c.PowerShell(`[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor 3072
Invoke-Expression ((New-Object System.Net.WebClient).DownloadString('https://community.chocolatey.org/install.ps1'))`)
	if err != nil {
		return err
	}
	c.RefreshPath()
	c.choco = true
	c.Log.Successf("Chocolatey instalado.")
	return nil
}

func (c *Ctx) chocoInstall(pkg, nome string) error {
	if err := c.ensureChocolatey(); err != nil {
		if c.Ctx.Err() != nil {
			return err
		}
		c.Log.Warnf("Não consegui instalar o Chocolatey para %s: %v", nome, err)
		return nil
	}
	c.Log.Infof("Instalando %s via Chocolatey...", nome)
	if err := c.Run("choco", "install", pkg, "-y", "--no-progress"); err != nil {
		if c.Ctx.Err() != nil {
			return err
		}
		c.Log.Warnf("Falha ao instalar %s via Chocolatey: %v", nome, err)
		return nil
	}
	c.RefreshPath()
	c.Log.Successf("%s instalado (Chocolatey).", nome)
	return nil
}
