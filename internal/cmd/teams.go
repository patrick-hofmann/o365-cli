package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/patrick-hofmann/o365-cli/v2/internal/auth"
	"github.com/patrick-hofmann/o365-cli/v2/internal/profile"
	"github.com/patrick-hofmann/o365-cli/v2/internal/teams"
)

var teamsCmd = &cobra.Command{
	Use:   "teams",
	Short: "Read and post Microsoft Teams chats and channels (JSON)",
	Long: `Reads Microsoft Teams through the separate Teams login (o365-cli auth login --teams).
All commands print JSON. With several Teams logins, pass --account.`,
}

var teamsChatsLimit, teamsMessagesLimit, teamsChannelMessagesLimit, teamsCallStatusLimit int
var teamsCallStatusChat string
var teamsPresenceUsers []string
var teamsPresenceChat string
var teamsSendChat, teamsSendTeam, teamsSendChannel, teamsSendTo, teamsSendText string

var teamsChatsCmd = &cobra.Command{
	Use:   "chats",
	Short: "List chats, most recent first",
	Long: `Lists chats with id, topic, members and last message time.

Examples:
  o365-cli teams chats
  o365-cli teams chats --limit 10 --account user@example.com`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTeams(teamsLogin, func(c *teams.Client, _ string) (any, error) { return c.ListChats(teamsChatsLimit) })
	},
}

var teamsMessagesCmd = &cobra.Command{
	Use:   "messages CHAT_ID",
	Short: "Show the newest messages of a chat",
	Long: `Shows sender, time and plain text of the newest messages of a chat, newest first.
System events (members added, calls) count towards --limit but are left out.

Examples:
  o365-cli teams messages 19:abc...@thread.v2 --limit 20`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTeams(teamsLogin, func(c *teams.Client, _ string) (any, error) { return c.ListMessages(args[0], teamsMessagesLimit) })
	},
}

var teamsCallStatusCmd = &cobra.Command{
	Use:   "call-status",
	Short: "Infer from a chat's history whether its newest call is still running",
	Long: `Reads the newest --limit messages of a chat and matches the call start and end events by callId.
Prints status (ended, possibly_active, none, unknown), callId, start and end time, the evidence time,
how many messages were scanned, whether that reached the start of the chat, and the reason.
The status is inferred from posted events, never a confirmed live state ("confirmed": false):
Graph can post an end late or not at all, so a start without an end only means "possibly_active".
"participants" stays null: chat history holds no live roster, and chat members or presence do not show
who is on the call.

Examples:
  o365-cli teams call-status --chat 19:abc...@thread.v2
  o365-cli teams call-status --chat 19:abc...@thread.v2 --limit 200 --account user@example.com`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if teamsCallStatusChat == "" {
			return fmt.Errorf("--chat is required")
		}
		return runTeams(teamsLogin, func(c *teams.Client, _ string) (any, error) {
			s, err := c.CallStatus(teamsCallStatusChat, teamsCallStatusLimit)
			if err != nil && strings.Contains(err.Error(), "status 403") {
				return nil, fmt.Errorf("%w: the Teams login may not read this chat's messages (not a member, or Chat.ReadWrite not granted); run 'auth login --teams'", err)
			}
			return s, err
		})
	},
}

var teamsListCmd = &cobra.Command{
	Use:         "list",
	Short:       "List the teams you have joined",
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTeams(teamsLogin, func(c *teams.Client, _ string) (any, error) { return c.ListTeams() })
	},
}

var teamsChannelsCmd = &cobra.Command{
	Use:         "channels TEAM_ID",
	Short:       "List the channels of a team",
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTeams(teamsLogin, func(c *teams.Client, _ string) (any, error) { return c.ListChannels(args[0]) })
	},
}

var teamsChannelMessagesCmd = &cobra.Command{
	Use:   "channel-messages TEAM_ID CHANNEL_ID",
	Short: "Show the most recently active posts of a team channel",
	Long: `Shows sender, time, plain text and reply count of the most recently active top-level posts of a
channel. Graph orders posts by the last activity in their thread, so a new reply moves an old post to the top.
Needs the separate channel message login (o365-cli auth login --channel-messages), which a tenant admin
must accept for the organisation. Get TEAM_ID from 'teams list' and CHANNEL_ID from 'teams channels'.

Examples:
  o365-cli teams channel-messages TEAM_ID 19:abc...@thread.tacv2 --limit 20`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTeams(channelMessageLogin, func(c *teams.Client, _ string) (any, error) {
			msgs, err := c.ListChannelMessages(args[0], args[1], teamsChannelMessagesLimit)
			if err != nil && strings.Contains(err.Error(), "status 403") {
				return nil, fmt.Errorf("%w: either you are not a member of this channel or the tenant lacks admin consent. %s", err, channelConsentHint)
			}
			return msgs, err
		})
	},
}

var teamsPresenceCmd = &cobra.Command{
	Use:   "presence",
	Short: "Show the Teams presence of users or of a chat's members",
	Long: `Prints id, name, email, availability and activity for each user given with --user, or for each
member of the chat given with --chat. Availability and activity are Graph's values (Available, Busy, Away,
Offline, PresenceUnknown, ...). A person whose presence could not be read keeps its place in the output
with "Unknown" and an error; the others are still shown.
Needs the separate presence login (o365-cli auth login --presence, Presence.Read.All).

Examples:
  o365-cli teams presence --user colleague@example.com
  o365-cli teams presence --chat 19:abc...@thread.v2`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.read"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if (len(teamsPresenceUsers) == 0) == (teamsPresenceChat == "") {
			return fmt.Errorf("pass either --user or --chat")
		}
		return runTeams(presenceLogin, func(c *teams.Client, _ string) (any, error) {
			var people []teams.Presence
			var err error
			if len(teamsPresenceUsers) > 0 {
				people, err = c.UserPresence(teamsPresenceUsers)
			} else {
				people, err = c.ChatPresence(teamsPresenceChat)
			}
			if err != nil && strings.Contains(err.Error(), "status 403") {
				return nil, fmt.Errorf("%w: %s", err, presenceConsentHint)
			}
			return people, err
		})
	},
}

// presenceConsentHint explains a refused presence request.
const presenceConsentHint = "reading presence needs Presence.Read.All; an existing login adds it with 'o365-cli auth login --presence'. If that login exists, the tenant's policy restricts presence or chat access"

var teamsSendCmd = &cobra.Command{
	Use:   "send",
	Short: "Post a plain-text message to a chat, a channel or a user",
	Long: `Posts --text as plain text, as the signed-in user, to a chat (--chat), a
channel (--team and --channel) or a user by email (--to), reusing the 1:1 chat with that user
or creating it. Prints the id and web link of the new message.
A sent message cannot be recalled unseen: send only text and recipients the owner approved.

Examples:
  o365-cli teams send --chat 19:abc...@thread.v2 --text "On my way"
  o365-cli teams send --team TEAM_ID --channel 19:def...@thread.tacv2 --text "Build is green"
  o365-cli teams send --to colleague@example.com --text "Do you have a minute?"`,
	Annotations: map[string]string{profile.AnnotationKey: "teams.send"},
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		toChat := teamsSendChat != "" && teamsSendTeam == "" && teamsSendChannel == "" && teamsSendTo == ""
		toChannel := teamsSendChat == "" && teamsSendTeam != "" && teamsSendChannel != "" && teamsSendTo == ""
		toUser := teamsSendChat == "" && teamsSendTeam == "" && teamsSendChannel == "" && teamsSendTo != ""
		if !toChat && !toChannel && !toUser {
			return fmt.Errorf("pass either --chat, both --team and --channel, or --to")
		}
		if toUser && (!strings.Contains(teamsSendTo, "@") || strings.ContainsAny(teamsSendTo, "'/ ")) {
			return fmt.Errorf("--to must be an email address, got %q", teamsSendTo)
		}
		if strings.TrimSpace(teamsSendText) == "" {
			return fmt.Errorf("--text must not be empty")
		}
		return runTeams(teamsLogin, func(c *teams.Client, account string) (any, error) {
			chat := teamsSendChat
			if toUser {
				var err error
				if chat, err = c.OneOnOneChat(account, teamsSendTo); err != nil {
					return nil, err
				}
			}
			return c.SendMessage(chat, teamsSendTeam, teamsSendChannel, teamsSendText)
		})
	},
}

func init() {
	teamsSendCmd.Flags().StringVar(&teamsSendChat, "chat", "", "Chat id (from 'teams chats')")
	teamsSendCmd.Flags().StringVar(&teamsSendTeam, "team", "", "Team id (from 'teams list'), with --channel")
	teamsSendCmd.Flags().StringVar(&teamsSendChannel, "channel", "", "Channel id (from 'teams channels'), with --team")
	teamsSendCmd.Flags().StringVar(&teamsSendTo, "to", "", "Email address of a user for a direct message; reuses or creates the 1:1 chat")
	teamsSendCmd.Flags().StringVar(&teamsSendText, "text", "", "Message text, sent as plain text")
	teamsPresenceCmd.Flags().StringSliceVar(&teamsPresenceUsers, "user", nil, "Email address of a user; repeat or comma-separate for several")
	teamsPresenceCmd.Flags().StringVar(&teamsPresenceChat, "chat", "", "Chat id (from 'teams chats'); shows all its members")
	teamsChatsCmd.Flags().IntVar(&teamsChatsLimit, "limit", 50, "Maximum number of chats (1-1000)")
	teamsMessagesCmd.Flags().IntVar(&teamsMessagesLimit, "limit", 20, "Maximum number of messages (1-1000)")
	teamsCallStatusCmd.Flags().StringVar(&teamsCallStatusChat, "chat", "", "Chat id (from 'teams chats')")
	teamsCallStatusCmd.Flags().IntVar(&teamsCallStatusLimit, "limit", 50, "Maximum number of messages to scan (1-1000)")
	teamsChannelMessagesCmd.Flags().IntVar(&teamsChannelMessagesLimit, "limit", 20, "Maximum number of posts (1-1000)")
	teamsCmd.AddCommand(teamsChatsCmd, teamsMessagesCmd, teamsCallStatusCmd, teamsListCmd, teamsChannelsCmd, teamsChannelMessagesCmd, teamsPresenceCmd, teamsSendCmd)
	rootCmd.AddCommand(teamsCmd)
}

// teamsLogin, channelMessageLogin and presenceLogin name a login's token client and the flag that creates it.
type teamsLoginKind struct {
	newClient func(clientID, cacheDir string) (*auth.OAuthClient, error)
	name      string
	flag      string
}

var (
	teamsLogin          = teamsLoginKind{auth.NewTeamsOAuthClient, "Teams", "--teams"}
	channelMessageLogin = teamsLoginKind{auth.NewChannelMessageOAuthClient, "channel message", "--channel-messages"}
	presenceLogin       = teamsLoginKind{auth.NewPresenceOAuthClient, "presence", "--presence"}
)

func runTeams(login teamsLoginKind, fetch func(c *teams.Client, account string) (any, error)) error {
	for _, limit := range []int{teamsChatsLimit, teamsMessagesLimit, teamsChannelMessagesLimit, teamsCallStatusLimit} {
		if limit < 1 || limit > 1000 {
			return fmt.Errorf("--limit must be between 1 and 1000, got %d", limit)
		}
	}
	ctx := context.Background()
	token, account, err := getTeamsToken(ctx, login)
	if err != nil {
		return err
	}
	data, err := fetch(teams.NewClient(token), account)
	if err != nil {
		return err
	}
	return outputJSON(data)
}

// getTeamsToken resolves the account among the logins of one kind like requireAccount does among mail logins.
func getTeamsToken(ctx context.Context, login teamsLoginKind) (string, string, error) {
	client, err := login.newClient(cfg.ClientID, cfg.CacheDir)
	if err != nil {
		return "", "", err
	}
	email := getExplicitAccount()
	if email == "" {
		accounts, err := client.ListAccounts(ctx)
		if err != nil {
			return "", "", fmt.Errorf("failed to read %s logins: %w", login.name, err)
		}
		switch len(accounts) {
		case 0:
			return "", "", fmt.Errorf("no %s login. Please run 'auth login %s'", login.name, login.flag)
		case 1:
			email = accounts[0]
		default:
			return "", "", fmt.Errorf("multiple %s logins, --account required. Use 'auth status' to see them", login.name)
		}
	}
	token, err := client.GetAccessToken(ctx, email)
	if err != nil {
		return "", "", fmt.Errorf("no %s login for %s; run 'o365-cli auth login %s --account %s': %w", login.name, email, login.flag, email, err)
	}
	return token, email, nil
}
