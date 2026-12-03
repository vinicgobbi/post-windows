package modules

import (
	"strings"

	"github.com/vinicgobbi/post-windows/internal/config"
)

// moduloApps monta um módulo que só instala uma lista de apps do winget.
func moduloApps(id, grupo, title, desc string, lista []config.App) Module {
	return Module{ID: id, Grupo: grupo, Title: title, Desc: desc, Run: func(c *Ctx) error {
		if err := c.installApps(lista); err != nil {
			return err
		}
		c.Log.Successf("%s: concluído.", title)
		return nil
	}}
}

var chrome = moduloApps("chrome", GrupoAplicativos, "Google Chrome",
	"Instala o Google Chrome (o instalador oficial, que se atualiza sozinho)",
	[]config.App{{ID: "Google.Chrome", Nome: "Google Chrome"}})

// O Thunderbird do post-install fica de fora: o Outlook novo já vem com o
// Windows (veja config.Apps).
var firefox = moduloApps("firefox", GrupoAplicativos, "Firefox",
	"Instala o Firefox (o instalador oficial da Mozilla, que se atualiza sozinho)",
	[]config.App{{ID: "Mozilla.Firefox", Nome: "Mozilla Firefox"}})

var bitwarden = moduloApps("bitwarden", GrupoAplicativos, "Bitwarden",
	"Instala o Bitwarden desktop (necessário para integração nativa com o navegador)",
	[]config.App{{ID: "Bitwarden.Bitwarden", Nome: "Bitwarden"}})

var apps = moduloApps("apps", GrupoAplicativos, "Aplicativos",
	"A lista de aplicativos (o equivalente aos Flatpaks do Linux): Postman, DBeaver, DevToys, Obsidian, Ente Auth, Gaphor, LibreOffice, OnlyOffice, Telegram, Vesktop, Spotify, WhatsApp, VLC, OBS Studio, qBittorrent, FileZilla, WinBox e Blip",
	config.Apps)

var jogos = moduloApps("jogos", GrupoAplicativos, "Jogos",
	"Steam, Heroic Games Launcher (Epic Games, GOG e Amazon Games num cliente só) e Prism Launcher (Minecraft)",
	config.Jogos)

var appsGitHub = Module{
	ID:    "apps_github",
	Grupo: GrupoAplicativos,
	Title: "Apps das releases do GitHub",
	Desc:  "ArtCraft Launcher pelo .msi da última release no GitHub (SHA-256 conferido), o equivalente aos AppImages do Linux",
	Run: func(c *Ctx) error {
		for _, app := range config.AppsGitHub {
			if err := instalarMSIGitHub(c, app); err != nil {
				return err
			}
		}
		c.Log.Successf("Apps das releases do GitHub instalados.")
		return nil
	},
}

// instalarMSIGitHub baixa o .msi da última release do app, conferindo o
// SHA-256, e o instala sem interação.
func instalarMSIGitHub(c *Ctx, app config.AppGitHub) error {
	c.Log.Infof("Instalando o %s (última release de %s)...", app.Nome, app.Repo)
	rel, err := ultimaRelease(c, app.Repo)
	if err != nil {
		return err
	}
	var msi assetGitHub
	for _, a := range rel.Assets {
		if strings.HasPrefix(a.Name, app.Prefixo) && strings.HasSuffix(a.Name, app.Sufixo) {
			msi = a
			break
		}
	}
	if msi.Name == "" {
		return errorf("nenhum %s*%s na release %s de %s", app.Prefixo, app.Sufixo, rel.Tag, app.Repo)
	}
	sum, err := rel.sha256(c, msi)
	if err != nil {
		return err
	}
	arq := c.Temp(msi.Name)
	if err := c.DownloadVerified(msi.URL, arq, sum); err != nil {
		return err
	}
	// 3010 e 1641: instalado, com reinício pendente.
	codigo, err := c.ExitCode("msiexec", "/i", arq, "/qn", "/norestart")
	if err != nil {
		return err
	}
	if codigo != 0 && codigo != 3010 && codigo != 1641 {
		return errorf("msiexec terminou com o código %d ao instalar o %s", codigo, app.Nome)
	}
	c.Log.Successf("%s %s instalado.", app.Nome, rel.Tag)
	return nil
}

var logitech = moduloApps("logitech", GrupoAplicativos, "Logi Options+ (Logitech)",
	"Software oficial da Logitech para mouse/teclado (o equivalente ao Solaar no Linux)",
	[]config.App{{ID: "Logitech.OptionsPlus", Nome: "Logi Options+"}})
