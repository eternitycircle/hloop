package main

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"hloop/internal/notify"
	"hloop/internal/sched"
	"hloop/internal/store"
)

func cmdNotify(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop notify setup slack|discord|teams|webhook|telegram|ntfy | test | status | off [channel|all] | totp setup|disable|status | policy allow|disable|clear|show | listen | service install|remove")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "setup":
		if len(rest) == 0 {
			return fmt.Errorf("usage: hloop notify setup slack|discord|teams|webhook|telegram|ntfy")
		}
		switch rest[0] {
		case "ntfy":
			return setupNtfy(rest[1:])
		case "telegram":
			return setupTelegram(rest[1:])
		case "slack":
			return setupSimpleWebhook("slack", rest[1:])
		case "discord":
			return setupSimpleWebhook("discord", rest[1:])
		case "teams":
			return setupSimpleWebhook("teams", rest[1:])
		case "webhook":
			return setupGenericWebhook(rest[1:])
		}
		return fmt.Errorf("unknown channel %q (slack, discord, teams, webhook, telegram, or ntfy)", rest[0])
	case "test":
		g, _ := store.LoadGlobal()
		d := notify.NewDispatcher(os.Stderr)
		d.G = g
		ch := d.Channels()
		if len(ch) == 0 {
			return fmt.Errorf("nothing configured (or all channels blocked by policy): hloop notify setup slack|discord|teams|webhook|telegram|ntfy")
		}
		d.Send(notify.Event{Kind: notify.KindComplete, Title: "hloop test", Body: "If you can read this, hloop notifications work.", Priority: 3})
		fmt.Println("Sent a test notification via:", strings.Join(ch, ", "))
		return nil
	case "status":
		g, _ := store.LoadGlobal()
		if g.Ntfy.Topic != "" {
			srv := g.Ntfy.Server
			if srv == "" {
				srv = "https://ntfy.sh"
			}
			fmt.Printf("ntfy: on  (server %s, topic %s)\n", srv, g.Ntfy.Topic)
		} else {
			fmt.Println("ntfy: off")
		}
		if g.Telegram.Token != "" && g.Telegram.ChatID != 0 {
			fmt.Printf("telegram: on (bot @%s, paired chat %d)\n", g.Telegram.BotUsername, g.Telegram.ChatID)
		} else {
			fmt.Println("telegram: off")
		}
		printPlatformStatus("slack", g.Slack.Mode, g.Slack.WebhookURL, g.Slack.BotToken, g.Slack.ChannelID)
		printPlatformStatus("discord", g.Discord.Mode, g.Discord.WebhookURL, g.Discord.BotToken, g.Discord.ChannelID)
		printPlatformStatus("teams", g.Teams.Mode, g.Teams.WebhookURL, g.Teams.AccessToken, g.Teams.ChannelID)
		if g.Webhook.URL != "" {
			signed := "unsigned"
			if g.Webhook.Secret != "" {
				signed = "HMAC-SHA256 signed"
			}
			fmt.Printf("webhook: on (%s)\n", signed)
		} else {
			fmt.Println("webhook: off")
		}
		if g.TOTP.Enabled {
			w := g.TOTP.WindowMinutes
			if w <= 0 {
				w = 15
			}
			fmt.Printf("totp (2FA): on (unlock window %dm)\n", w)
		} else {
			fmt.Println("totp (2FA): off")
		}
		if envAllow := strings.TrimSpace(os.Getenv("HLOOP_ALLOWED_CHANNELS")); envAllow != "" {
			fmt.Printf("policy: env HLOOP_ALLOWED_CHANNELS=%s\n", envAllow)
		} else if len(g.Policy.AllowedChannels) > 0 || len(g.Policy.DisabledChannels) > 0 {
			fmt.Printf("policy: allowed=%v disabled=%v\n", g.Policy.AllowedChannels, g.Policy.DisabledChannels)
		}
		fmt.Printf("desktop alerts: %v\n", !g.NoDesktop)
		fmt.Println("service:", map[bool]string{true: "installed", false: "not installed"}[sched.Installed(sched.Spec{Kind: "listen"})])
		return nil
	case "off", "remove":
		which := "all"
		if len(rest) > 0 {
			which = rest[0]
		}
		g, _ := store.LoadGlobal()
		switch which {
		case "ntfy":
			g.Ntfy = store.NtfyCfg{}
		case "telegram":
			g.Telegram = store.TelegramCfg{}
		case "slack":
			g.Slack = store.SlackCfg{}
		case "discord":
			g.Discord = store.DiscordCfg{}
		case "teams":
			g.Teams = store.TeamsCfg{}
		case "webhook":
			g.Webhook = store.WebhookCfg{}
		case "desktop":
			g.NoDesktop = true
		case "all":
			g.Ntfy, g.Telegram = store.NtfyCfg{}, store.TelegramCfg{}
			g.Slack, g.Discord, g.Teams, g.Webhook = store.SlackCfg{}, store.DiscordCfg{}, store.TeamsCfg{}, store.WebhookCfg{}
		default:
			return fmt.Errorf("usage: hloop notify off [ntfy|telegram|slack|discord|teams|webhook|desktop|all]")
		}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Println("Turned off:", which)
		return nil
	case "totp":
		return cmdNotifyTOTP(rest)
	case "policy":
		return cmdNotifyPolicy(rest)
	case "role":
		return cmdNotifyRole(rest)
	case "mode":
		return cmdNotifyMode(rest)
	case "listen":
		g, _ := store.LoadGlobal()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		bot := notify.NewBot(g, exePath(), os.Stdout)
		d := notify.NewDispatcher(os.Stderr)
		d.G = g
		var started int
		errCh := make(chan error, 4)
		if store.ResolveSecret(g.Telegram.Token) != "" && g.Telegram.ChatID != 0 && store.ChannelAllowed(g, "telegram") {
			started++
			go func() { errCh <- bot.Listen(ctx) }()
		}
		if g.Slack.Mode == "2-way" && store.ResolveSecret(g.Slack.BotToken) != "" && g.Slack.ChannelID != "" && store.ChannelAllowed(g, "slack") {
			started++
			go func() { errCh <- notify.ListenSlack(ctx, bot, d) }()
		}
		if g.Discord.Mode == "2-way" && store.ResolveSecret(g.Discord.BotToken) != "" && g.Discord.ChannelID != "" && store.ChannelAllowed(g, "discord") {
			started++
			go func() { errCh <- notify.ListenDiscord(ctx, bot, d) }()
		}
		if started == 0 {
			return fmt.Errorf("no 2-way channels configured (run `hloop notify setup telegram`, `hloop notify setup slack --bot`, or `hloop notify setup discord --bot`)")
		}
		return <-errCh
	case "service":
		if len(rest) == 0 || (rest[0] != "install" && rest[0] != "remove") {
			return fmt.Errorf("usage: hloop notify service install|remove")
		}
		spec := sched.Spec{Kind: "listen", Exe: exePath()}
		if rest[0] == "remove" {
			if err := sched.Remove(spec); err != nil {
				return err
			}
			fmt.Println("Chat listener service removed.")
			return nil
		}
		g, _ := store.LoadGlobal()
		if g.Telegram.Token == "" {
			return fmt.Errorf("telegram is not set up yet: hloop notify setup telegram")
		}
		desc, err := sched.Install(spec)
		if err != nil {
			return err
		}
		fmt.Println("Installed:", desc)
		fmt.Println("The chat listener starts at login/boot. Start it now with: hloop notify listen")
		return nil
	}
	return fmt.Errorf("unknown notify command %q", sub)
}

func setupNtfy(args []string) error {
	fs := newFS("notify setup ntfy")
	server := fs.String("server", "", "ntfy server (default https://ntfy.sh)")
	topic := fs.String("topic", "", "topic name (default: a random unguessable one)")
	token := fs.String("token", "", "access token for a protected server")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if *server != "" {
		u, err := url.Parse(*server)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return fmt.Errorf("--server must be a full URL such as https://ntfy.example.com")
		}
		if u.Scheme == "http" {
			host := u.Hostname()
			local := host == "localhost" || host == "127.0.0.1" || host == "::1"
			if *token != "" && !local {
				return fmt.Errorf("refusing to send an access token over plain http; use https")
			}
			fmt.Fprintln(os.Stderr, "warning: plain http sends your alerts unencrypted; use https unless this server is on a trusted network")
		}
	}
	if *topic != "" && !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(*topic) {
		return fmt.Errorf("--topic may only contain letters, digits, - and _ (up to 64 characters)")
	}
	g, _ := store.LoadGlobal()
	g.Ntfy.Server = strings.TrimRight(*server, "/")
	g.Ntfy.Topic = *topic
	if g.Ntfy.Topic == "" {
		g.Ntfy.Topic = notify.NewTopic()
	}
	g.Ntfy.Token = *token
	if err := store.SaveGlobal(g); err != nil {
		return err
	}
	srv := g.Ntfy.Server
	if srv == "" {
		srv = "https://ntfy.sh"
	}
	fmt.Println("ntfy alerts enabled (one-way: your computer -> your phone).")
	fmt.Println("On your phone: install the free ntfy app (iOS/Android), tap +, and subscribe to:")
	fmt.Printf("\n    server: %s\n    topic:  %s\n\n", srv, g.Ntfy.Topic)
	fmt.Println("On the public server the topic name is the only protection: treat it like a password.")
	fmt.Println("Alerts contain task titles and blocker text and pass through the ntfy server in readable form;")
	fmt.Println("for anything sensitive, self-host ntfy (--server https://... --token ...) or use Telegram.")
	d := notify.NewDispatcher(os.Stderr)
	d.Send(notify.Event{Kind: notify.KindComplete, Title: "hloop connected", Body: "Notifications are working."})
	fmt.Println("A test notification was sent.")
	return nil
}

func setupTelegram(args []string) error {
	fs := newFS("notify setup telegram")
	token := fs.String("token", "", "bot token from @BotFather (omit to be prompted; avoids shell history)")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	tok := strings.TrimSpace(*token)
	r := bufio.NewReader(os.Stdin)
	if tok == "" {
		fmt.Println("Two-way phone control uses a private Telegram bot that only you can talk to.")
		fmt.Println()
		fmt.Println("1. In Telegram, open a chat with @BotFather and send /newbot")
		fmt.Println("2. Choose a name and a username ending in 'bot'")
		fmt.Println("3. Paste the token BotFather gives you below")
		fmt.Println()
		tok = prompt(r, "Bot token", "")
	}
	if tok == "" {
		return fmt.Errorf("no token given")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	tg := notify.NewTG(tok)
	me, err := tg.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("that token was not accepted: %v", err)
	}
	code := notify.NewPairCode()
	fmt.Printf("\nBot found: @%s\n\n", me.Username)
	fmt.Println("Now pair your phone. Either tap this link on your phone:")
	fmt.Printf("\n    https://t.me/%s?start=%s\n\n", me.Username, code)
	fmt.Printf("or open @%s and send:\n\n    /pair %s\n\n", me.Username, code)
	fmt.Println("Waiting up to 5 minutes (stop `hloop notify listen` first if it is running)...")
	user, chat, offset, err := tg.Pair(ctx, code, 5*time.Minute)
	if err != nil {
		return err
	}
	g, _ := store.LoadGlobal()
	g.Telegram = store.TelegramCfg{Token: tok, BotUsername: me.Username, UserID: user.ID, ChatID: chat.ID}
	if err := store.SaveGlobal(g); err != nil {
		return err
	}
	_ = store.UpdateTGState(func(s *store.TGState) {
		if offset > s.Offset {
			s.Offset = offset
		}
	})
	_, _ = tg.SendMessage(ctx, chat.ID, "Paired. I'll message you when the loop needs you. Send /help to see what you can do from here.", false, nil)
	fmt.Printf("Paired with %q. Only this Telegram account can control your projects.\n\n", orNone(user.Username))
	fmt.Println("Alerts are on. To also accept commands from your phone, keep the listener running:")
	fmt.Println("    hloop notify listen            (foreground)")
	fmt.Println("    hloop notify service install   (start automatically at login/boot)")
	return nil
}

func printPlatformStatus(name, mode, webhookURL, botOrAccessToken, channelID string) {
	if botOrAccessToken != "" {
		m := mode
		if m == "" {
			m = "2-way"
		}
		if channelID != "" {
			fmt.Printf("%s: on (%s bot, channel %s)\n", name, m, channelID)
		} else {
			fmt.Printf("%s: on (%s bot)\n", name, m)
		}
		return
	}
	if webhookURL != "" {
		if strings.HasPrefix(strings.TrimSpace(webhookURL), "env:") {
			fmt.Printf("%s: on (1-way webhook, %s)\n", name, strings.TrimSpace(webhookURL))
			return
		}
		fmt.Printf("%s: on (1-way webhook)\n", name)
		return
	}
	fmt.Printf("%s: off\n", name)
}

func setupSimpleWebhook(kind string, args []string) error {
	fs := newFS("notify setup " + kind)
	rawURL := fs.String("url", "", "incoming webhook URL (or env:VAR_NAME)")
	botMode := fs.Bool("bot", false, "configure bot token + immutable owner user ID (Slack/Discord)")
	ssoMode := fs.Bool("sso", false, "configure Microsoft Entra ID Device Code SSO (Teams)")
	botToken := fs.String("token", "", "bot token (or env:VAR_NAME)")
	appToken := fs.String("app-token", "", "Slack Socket Mode app token xapp-... (or env:VAR_NAME)")
	channelID := fs.String("channel", "", "target channel ID")
	ownerID := fs.String("owner", "", "your immutable user ID (single-user lock by default)")
	tenantID := fs.String("tenant", "common", "Microsoft Entra tenant ID (for Teams --sso)")
	clientID := fs.String("client-id", "", "Microsoft Entra app client ID (for Teams --sso)")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}

	// If the user ran interactively without specifying --url, --bot, or --sso,
	// ask whether they want 1-way alerts or 2-way remote control.
	if *rawURL == "" && !*botMode && !*ssoMode {
		r := bufio.NewReader(os.Stdin)
		fmt.Printf("How would you like to use %s?\n", kind)
		fmt.Println("  1) 1-way (alerts only via incoming webhook)")
		fmt.Println("  2) 2-way (alerts + remote control commands with RBAC)")
		choice := strings.ToLower(strings.TrimSpace(prompt(r, "Choose 1 or 2", "2")))
		if choice == "2" || choice == "2-way" {
			if kind == "teams" {
				*ssoMode = true
			} else {
				*botMode = true
			}
		}
	}

	if *botMode && (kind == "slack" || kind == "discord") {
		r := bufio.NewReader(os.Stdin)
		if kind == "slack" {
			fmt.Println("Slack Bot Setup Guide:")
			fmt.Println("  1. Create a Slack App with 1-click manifest (pre-configured for Socket Mode):")
			fmt.Println("     " + notify.SlackManifestURL())
			fmt.Println("     (Or create one manually at https://api.slack.com/apps)")
			fmt.Println("  2. Install the app to your workspace (OAuth & Permissions -> Install to Workspace)")
			fmt.Println("     and copy the Bot User OAuth Token (xoxb-...).")
			fmt.Println("  3. Invite the bot to your target channel in Slack with: /invite @<bot-name>")
			fmt.Println()
			fmt.Println("How to find your Slack IDs:")
			fmt.Println("  - User ID: Click your profile picture -> Profile -> More (...) -> Copy member ID (e.g. U0123456789)")
			fmt.Println("  - Channel ID: Right-click the channel -> View channel details -> copy Channel ID at the bottom (e.g. C0123456789)")
			fmt.Println()
		} else {
			fmt.Println("Discord Bot Setup Guide:")
			fmt.Println("  1. Create an application at https://discord.com/developers/applications")
			fmt.Println("  2. Open the Bot tab -> click Reset Token to get your Bot Token.")
			fmt.Println("  3. Under Bot -> Privileged Gateway Intents, enable Message Content Intent (required for / commands).")
			fmt.Println("  4. Under OAuth2 -> URL Generator, select the 'bot' scope and permissions:")
			fmt.Println("     View Channels, Read Message History, and Send Messages.")
			fmt.Println("     Open the generated URL to invite the bot to your server.")
			fmt.Println()
			fmt.Println("How to find your Discord IDs:")
			fmt.Println("  - Enable Developer Mode: Discord User Settings -> Advanced -> Developer Mode.")
			fmt.Println("  - User ID: Right-click your profile/username -> Copy User ID (numeric).")
			fmt.Println("  - Channel ID: Right-click the target channel (e.g. #general) -> Copy Channel ID (numeric, not the channel name).")
			fmt.Println()
		}
		tok := strings.TrimSpace(*botToken)
		if tok == "" {
			tok = prompt(r, "Bot token (or env:VAR_NAME)", "")
		}
		if tok == "" {
			return fmt.Errorf("no bot token given")
		}
		owner := strings.TrimSpace(*ownerID)
		if owner == "" {
			owner = prompt(r, "Your immutable user ID (locks bot to you by default)", "")
		}
		ch := strings.TrimSpace(*channelID)
		if ch == "" && kind == "slack" {
			if chans, err := notify.SlackListChannels(context.Background(), nil, "", tok); err == nil && len(chans) > 0 {
				fmt.Println("Available Slack channels:")
				for _, c := range chans {
					fmt.Printf("  %s  #%s\n", c.ID, c.Name)
				}
			}
		}
		if ch == "" {
			if kind == "discord" {
				ch = prompt(r, "Target channel ID (numeric, e.g. 1234567890123456789)", "")
			} else {
				ch = prompt(r, "Target channel ID (optional, e.g. C0123456789)", "")
			}
		}
		g, _ := store.LoadGlobal()
		if kind == "slack" {
			g.Slack.Mode = "2-way"
			g.Slack.BotToken = tok
			g.Slack.AppToken = strings.TrimSpace(*appToken)
			g.Slack.ChannelID = ch
			g.Slack.OwnerUserID = owner
		} else {
			g.Discord.Mode = "2-way"
			g.Discord.BotToken = tok
			g.Discord.ChannelID = ch
			g.Discord.OwnerUserID = owner
		}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Printf("%s 2-way bot configured (locked to owner ID %q; use `hloop notify role` for team access, `hloop notify mode %s 1-way` to switch).\n", kind, orNone(owner), kind)
		fmt.Println("Start listening for inbound commands with: hloop notify listen")
		return nil
	}

	if *ssoMode && kind == "teams" {
		r := bufio.NewReader(os.Stdin)
		fmt.Println("Microsoft Teams (Entra ID) Setup Guide:")
		fmt.Println("  1. Register an app in Microsoft Entra ID:")
		fmt.Println("     https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade")
		fmt.Println("  2. Under Authentication, enable 'Allow public client flows' (required for device code login).")
		fmt.Println("  3. Under API permissions, add delegated Microsoft Graph permissions:")
		fmt.Println("     ChannelMessage.Read.All, ChannelMessage.Send, Team.ReadBasic.All, Channel.ReadBasic.All")
		fmt.Println("  4. Copy the Application (client) ID from the app Overview page.")
		fmt.Println()
		fmt.Println("How to find your Teams IDs:")
		fmt.Println("  - User ID: In Microsoft Entra ID -> Users -> select your user -> copy Object ID (UUID).")
		fmt.Println("  - Team ID & Channel ID: In Teams, click '...' on the channel -> Get link to channel.")
		fmt.Println("    'groupId' is the Team ID and the '19:...@thread.tacv2' segment is the Channel ID.")
		fmt.Println()
		cid := strings.TrimSpace(*clientID)
		if cid == "" {
			cid = prompt(r, "Microsoft Entra App Client ID", "")
		}
		if cid == "" {
			return fmt.Errorf("client-id is required for Teams --sso")
		}
		dc, err := notify.TeamsStartDeviceCode(context.Background(), nil, "", *tenantID, cid)
		if err != nil {
			return err
		}
		fmt.Printf("\nOpen %s in your browser and enter code: %s\n\n", dc.VerificationURI, dc.UserCode)
		g, _ := store.LoadGlobal()
		g.Teams.Mode = "2-way"
		g.Teams.TenantID = *tenantID
		g.Teams.ClientID = cid
		g.Teams.OwnerUserID = strings.TrimSpace(*ownerID)
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Println("Teams Entra ID 2-way SSO settings saved. Set access_token / team_id / channel_id once signed in.")
		return nil
	}

	u := strings.TrimSpace(*rawURL)
	if u == "" {
		r := bufio.NewReader(os.Stdin)
		fmt.Printf("Enter your %s webhook URL (or env:VAR_NAME to avoid storing it in plaintext):\n", kind)
		u = prompt(r, "Webhook URL", "")
	}
	if u == "" {
		return fmt.Errorf("no webhook URL given")
	}
	if !strings.HasPrefix(u, "env:") {
		if parsed, err := url.Parse(u); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("webhook URL must start with https:// (or env:VAR_NAME)")
		}
	}
	g, _ := store.LoadGlobal()
	switch kind {
	case "slack":
		g.Slack.Mode = "1-way"
		g.Slack.WebhookURL = u
	case "discord":
		g.Discord.Mode = "1-way"
		g.Discord.WebhookURL = u
	case "teams":
		g.Teams.Mode = "1-way"
		g.Teams.WebhookURL = u
	}
	if err := store.SaveGlobal(g); err != nil {
		return err
	}
	fmt.Printf("%s 1-way notifications enabled. Test with: hloop notify test\n", kind)
	fmt.Printf("Switch to 2-way later with: hloop notify setup %s --bot (or `hloop notify mode %s 2-way`)\n", kind, kind)
	fmt.Printf("Remove later with: hloop notify off %s\n", kind)
	return nil
}

func setupGenericWebhook(args []string) error {
	fs := newFS("notify setup webhook")
	rawURL := fs.String("url", "", "webhook URL (or env:VAR_NAME)")
	secret := fs.String("secret", "", "optional HMAC-SHA256 signing secret (or env:VAR_NAME)")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	u := strings.TrimSpace(*rawURL)
	sec := strings.TrimSpace(*secret)
	if u == "" {
		r := bufio.NewReader(os.Stdin)
		u = prompt(r, "Webhook URL (https://... or env:VAR_NAME)", "")
		if sec == "" {
			sec = prompt(r, "HMAC-SHA256 signing secret (optional, or env:VAR_NAME)", "")
		}
	}
	if u == "" {
		return fmt.Errorf("no webhook URL given")
	}
	if !strings.HasPrefix(u, "env:") {
		if parsed, err := url.Parse(u); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("webhook URL must start with https:// (or env:VAR_NAME)")
		}
	}
	g, _ := store.LoadGlobal()
	g.Webhook = store.WebhookCfg{URL: u, Secret: sec}
	if err := store.SaveGlobal(g); err != nil {
		return err
	}
	fmt.Println("Generic webhook enabled. Test with: hloop notify test")
	fmt.Println("Remove later with: hloop notify off webhook")
	return nil
}

func cmdNotifyTOTP(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop notify totp setup [--window 15] | disable | status")
	}
	switch args[0] {
	case "setup":
		fs := newFS("notify totp setup")
		window := fs.Int("window", 15, "unlock duration in minutes")
		noVerify := fs.Bool("no-verify", false, "skip the 6-digit confirmation check (for non-interactive setup)")
		if _, err := parseArgs(fs, args[1:]); err != nil {
			return err
		}
		sec, err := notify.GenerateTOTPSecret()
		if err != nil {
			return err
		}
		uri := notify.TOTPURI("user", sec)
		fmt.Println("Add hloop to your authenticator app (Google Authenticator, 1Password, Authy, Bitwarden, etc.):")
		fmt.Println()
		if qr, ok := notify.RenderQR(uri); ok {
			fmt.Print(qr)
			fmt.Println()
		} else {
			fmt.Println("  (Tip: install `qrencode` for a scannable terminal QR code)")
		}
		fmt.Printf("  Manual key: %s\n", notify.FormatTOTPSecret(sec))
		fmt.Printf("  URI:        %s\n\n", uri)

		if !*noVerify {
			r := bufio.NewReader(os.Stdin)
			code := prompt(r, "Enter the 6-digit code from your authenticator app to confirm", "")
			if !notify.VerifyTOTP(sec, code, time.Now()) {
				return fmt.Errorf("code did not match; 2FA was NOT enabled (check your device clock and try again)")
			}
		}

		g, _ := store.LoadGlobal()
		g.TOTP = store.TOTPCfg{Enabled: true, Secret: sec, WindowMinutes: *window}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Printf("2FA (TOTP) enabled (unlock window: %d minutes).\n", *window)
		fmt.Println("Unlock high-impact remote commands with: /unlock <6-digit-code>")
		return nil
	case "disable":
		g, _ := store.LoadGlobal()
		g.TOTP = store.TOTPCfg{}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Println("2FA (TOTP) disabled.")
		return nil
	case "status":
		g, _ := store.LoadGlobal()
		if g.TOTP.Enabled {
			w := g.TOTP.WindowMinutes
			if w <= 0 {
				w = 15
			}
			fmt.Printf("totp (2FA): on (unlock window %dm)\n", w)
		} else {
			fmt.Println("totp (2FA): off")
		}
		return nil
	}
	return fmt.Errorf("usage: hloop notify totp setup [--window 15] | disable | status")
}

func cmdNotifyPolicy(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop notify policy allow <ch1,ch2> | disable <ch1,ch2> | clear | show")
	}
	g, _ := store.LoadGlobal()
	switch args[0] {
	case "show":
		if envAllow := strings.TrimSpace(os.Getenv("HLOOP_ALLOWED_CHANNELS")); envAllow != "" {
			fmt.Printf("HLOOP_ALLOWED_CHANNELS=%s (overrides config)\n", envAllow)
		}
		fmt.Printf("allowed_channels:  %v\n", g.Policy.AllowedChannels)
		fmt.Printf("disabled_channels: %v\n", g.Policy.DisabledChannels)
		return nil
	case "clear":
		g.Policy = store.NotifyPolicy{}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Println("Notification channel policy cleared.")
		return nil
	case "allow", "disable":
		if len(args) < 2 {
			return fmt.Errorf("usage: hloop notify policy %s <slack,teams,...>", args[0])
		}
		var list []string
		for _, p := range strings.Split(args[1], ",") {
			if s := strings.ToLower(strings.TrimSpace(p)); s != "" {
				list = append(list, s)
			}
		}
		if args[0] == "allow" {
			g.Policy.AllowedChannels = list
		} else {
			g.Policy.DisabledChannels = list
		}
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Printf("Updated policy (%s): %v\n", args[0], list)
		return nil
	}
	return fmt.Errorf("usage: hloop notify policy allow <ch1,ch2> | disable <ch1,ch2> | clear | show")
}

func cmdNotifyRole(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop notify role set <channel> <user-id> viewer|approver|admin | list | remove <channel> <user-id>")
	}
	g, _ := store.LoadGlobal()
	switch args[0] {
	case "list":
		if len(g.Roles) == 0 {
			fmt.Println("No additional roles configured (single-user lock: paired owner only).")
			return nil
		}
		for k, v := range g.Roles {
			fmt.Printf("  %-28s %s\n", k, v)
		}
		return nil
	case "set":
		if len(args) < 4 {
			return fmt.Errorf("usage: hloop notify role set <slack|discord|teams> <immutable-user-id> <viewer|approver|admin>")
		}
		ch, uid, role := strings.ToLower(strings.TrimSpace(args[1])), strings.TrimSpace(args[2]), strings.ToLower(strings.TrimSpace(args[3]))
		if !store.ValidRole(role) {
			return fmt.Errorf("invalid role %q (use viewer, approver, or admin)", role)
		}
		if g.Roles == nil {
			g.Roles = map[string]string{}
		}
		g.Roles[ch+":"+uid] = role
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Printf("Set %s:%s -> %s\n", ch, uid, role)
		return nil
	case "remove":
		if len(args) < 3 {
			return fmt.Errorf("usage: hloop notify role remove <channel> <immutable-user-id>")
		}
		key := strings.ToLower(strings.TrimSpace(args[1])) + ":" + strings.TrimSpace(args[2])
		delete(g.Roles, key)
		if err := store.SaveGlobal(g); err != nil {
			return err
		}
		fmt.Println("Removed role for:", key)
		return nil
	}
	return fmt.Errorf("usage: hloop notify role set <channel> <user-id> viewer|approver|admin | list | remove <channel> <user-id>")
}

func cmdNotifyMode(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: hloop notify mode <slack|discord|teams> <1-way|2-way>")
	}
	ch := strings.ToLower(strings.TrimSpace(args[0]))
	mode := strings.ToLower(strings.TrimSpace(args[1]))
	if mode != "1-way" && mode != "2-way" {
		return fmt.Errorf("mode must be 1-way or 2-way")
	}
	g, _ := store.LoadGlobal()
	switch ch {
	case "slack":
		g.Slack.Mode = mode
	case "discord":
		g.Discord.Mode = mode
	case "teams":
		g.Teams.Mode = mode
	default:
		return fmt.Errorf("channel must be slack, discord, or teams")
	}
	if err := store.SaveGlobal(g); err != nil {
		return err
	}
	fmt.Printf("Set %s notification mode to %s.\n", ch, mode)
	if mode == "2-way" {
		fmt.Println("Start listening for inbound commands with: hloop notify listen")
	}
	return nil
}

// ---------- schedule ----------

func cmdSchedule(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop schedule install [--every 8] [--no-boot] | remove | status")
	}
	sub, rest := args[0], args[1:]
	fs := newFS("schedule " + sub)
	dir := fs.String("C", "", "project directory or name")
	every := fs.Int("every", 8, "run every N hours")
	noBoot := fs.Bool("no-boot", false, "do not also run at login/boot")
	if _, err := parseArgs(fs, rest); err != nil {
		return err
	}
	p, cfg, err := loadProject(*dir)
	if err != nil {
		return err
	}
	name := projectName(p, cfg)
	spec := sched.Spec{Kind: "run", Name: name, Root: p.Root, Exe: exePath(), EveryHours: *every, AtBoot: !*noBoot}
	switch sub {
	case "install":
		if *every < 1 || *every > 24 {
			return fmt.Errorf("--every must be between 1 and 24 hours")
		}
		desc, err := sched.Install(spec)
		if err != nil {
			return err
		}
		fmt.Printf("Scheduled %q every %d hour(s)%s.\n  %s\n", name, *every, map[bool]string{true: " and at login/boot", false: ""}[!*noBoot], desc)
		fmt.Println("Runs skip themselves while a quota backoff or a blocker is active, so a short interval is safe.")
		return nil
	case "remove":
		if err := sched.Remove(spec); err != nil {
			return err
		}
		fmt.Println("Schedule removed.")
		return nil
	case "status":
		fmt.Println("scheduled:", sched.Installed(spec))
		return nil
	}
	return fmt.Errorf("unknown schedule command %q", sub)
}
