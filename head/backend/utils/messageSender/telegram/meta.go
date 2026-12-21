package telegram

type Addition struct {
	BotToken        string `json:"bot_token" required:"true"`
	ChatID          string `json:"chat_id" required:"true"`
	MessageThreadID string `json:"message_thread_id" help:"Optional. Unique identifier of a message thread to which the message belongs; for supergroups only"`
	Endpoint        string `json:"endpoint" required:"true" default:"https://api.telegram.org/bot" help:"Telegram API endpoint, default is https://api.telegram.org/bot"`
	CommandsEnabled bool   `json:"commands_enabled" help:"Allow /status and /offline in this numeric chat ID and optional topic. Requires exclusive access to getUpdates (no webhook)."`
	AdminUserID     string `json:"admin_user_id" help:"Only this numeric Telegram user ID receives the Mini App button in private chat. ENB login is required."`
	MiniAppOrigin   string `json:"mini_app_origin" help:"Optional HTTPS origin of ENB Head, e.g. https://head.example.org. Leave blank to disable the Mini App button."`
}
