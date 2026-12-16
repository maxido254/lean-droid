package app

import "regexp"

var packageRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$`)

// ValidPackage reports whether s looks like an Android package name. Every
// package name that reaches adb or the filesystem goes through this check.
func ValidPackage(s string) bool { return len(s) <= 255 && packageRe.MatchString(s) }

// Game is one entry of the built-in "Get on Google Play" shelf.
type Game struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	Genre   string `json:"genre"`
	Note    string `json:"note,omitempty"`
}

const antiCheat = "Online anti-cheat may restrict or ban emulator play"

// Catalog is a hand-picked shelf of popular games. LeanDroid does not host or
// download any of them: "Get" opens the game's page in the emulator's own
// Google Play Store.
var Catalog = []Game{
	{"com.mojang.minecraftpe", "Minecraft", "Sandbox", ""},
	{"com.roblox.client", "Roblox", "Sandbox", ""},
	{"com.innersloth.spacemafia", "Among Us", "Party", ""},
	{"com.kiloo.subwaysurf", "Subway Surfers", "Runner", ""},
	{"com.imangi.templerun2", "Temple Run 2", "Runner", ""},
	{"com.halfbrick.fruitninja", "Fruit Ninja", "Arcade", ""},
	{"com.king.candycrushsaga", "Candy Crush Saga", "Puzzle", ""},
	{"com.supercell.clashofclans", "Clash of Clans", "Strategy", ""},
	{"com.supercell.clashroyale", "Clash Royale", "Strategy", ""},
	{"com.supercell.brawlstars", "Brawl Stars", "Action", ""},
	{"com.miHoYo.GenshinImpact", "Genshin Impact", "RPG", "Heavy 3D: needs a real GPU"},
	{"com.mobile.legends", "Mobile Legends: Bang Bang", "MOBA", ""},
	{"com.nianticlabs.pokemongo", "Pokemon GO", "AR", "Needs GPS; limited on a PC"},
	{"com.gameloft.android.ANMP.GloftA9HM", "Asphalt 9: Legends", "Racing", "Heavy 3D: needs a real GPU"},
	{"com.activision.callofduty.shooter", "Call of Duty: Mobile", "Shooter", antiCheat},
	{"com.tencent.ig", "PUBG MOBILE", "Shooter", antiCheat},
	{"com.dts.freefireth", "Free Fire", "Shooter", antiCheat},
}
