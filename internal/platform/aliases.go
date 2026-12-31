package platform

// AppAliases maps localized app names a model may produce to the name
// macOS `open -a` accepts. Models often answer in the user's language.
var AppAliases = map[string]string{
	"备忘录": "Notes", "提醒事项": "Reminders", "日历": "Calendar",
	"邮件": "Mail", "信息": "Messages", "照片": "Photos",
	"音乐": "Music", "播客": "Podcasts", "地图": "Maps",
	"天气": "Weather", "时钟": "Clock", "计算器": "Calculator",
	"系统设置": "System Settings", "系统偏好设置": "System Settings",
	"访达": "Finder", "终端": "Terminal", "预览": "Preview",
	"文本编辑": "TextEdit", "通讯录": "Contacts", "股市": "Stocks",
	"语音备忘录": "Voice Memos", "查找": "Find My", "快捷指令": "Shortcuts",
	"图书": "Books", "新闻": "News", "家庭": "Home", "钱包": "Wallet",
	"活动监视器": "Activity Monitor", "磁盘工具": "Disk Utility",
	"钥匙串访问": "Keychain Access", "字体册": "Font Book",
	"截屏": "Screenshot", "系统信息": "System Information",
	"控制台": "Console", "便笺": "Stickies", "国际象棋": "Chess",
}

// ResolveAppName returns the open-able name for a model-supplied app name.
func ResolveAppName(name string) string {
	if en, ok := AppAliases[name]; ok {
		return en
	}
	return name
}
