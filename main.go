// Discord Rich Presence Plugin for Navidrome
//
// This plugin integrates Navidrome with Discord Rich Presence. It shows how a plugin can
// keep a real-time connection to an external service while remaining completely stateless.
//
// Capabilities: Scrobbler, SchedulerCallback, WebSocketCallback
//
// NOTE: This plugin is for demonstration purposes only. It relies on the user's Discord
// token being stored in the Navidrome configuration file, which is not secure and may be
// against Discord's terms of service. Use it at your own risk.
package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scheduler"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
	"github.com/navidrome/navidrome/plugins/pdk/go/websocket"
)

// Configuration keys
const (
	clientIDKey             = "clientid"
	usersKey                = "users"
	activityNameKey         = "activityname"
	activityNameTemplateKey = "activitynametemplate"
	spotifyLinksKey         = "spotifylinks"
	caaEnabledKey           = "caaenabled"
	uguuEnabledKey          = "uguuenabled"
)

const (
	navidromeWebsiteURL = "https://www.navidrome.org"

	// navidromeLogoURL is used as fallback large image when track artwork is unavailable.
	navidromeLogoURL = "https://raw.githubusercontent.com/navidrome/website/refs/heads/master/assets/icons/logo.webp"

	pauseIconURL = "https://raw.githubusercontent.com/navidrome/navidrome/800bfacfb8e85c33692373b10ddbd27388f262d2/assets/pause.png"
)

// Playback states from PlaybackReportRequest.State
const (
	statePlaying = "playing"
	statePaused  = "paused"
	stateStopped = "stopped"
	stateExpired = "expired"
)

// Activity name display options
const (
	activityNameDefault = "Default"
	activityNameTrack   = "Track"
	activityNameArtist  = "Artist"
	activityNameAlbum   = "Album"
	activityNameCustom  = "Custom"
)

// Scheduler payloads
const (
	payloadPauseTimeout = "pause_timeout"
)

// Pause timeout configuration
const (
	pauseTimeoutSeconds = 120
)

// userConfig represents a user-token mapping from the config
type userConfig struct {
	Username       string `json:"username"`
	Token          string `json:"token"`
	PresenceStatus string `json:"presencestatus"`
}

// discordPlugin implements the scrobbler and scheduler interfaces.
type discordPlugin struct{}

// rpc handles Discord gateway communication (via websockets).
var rpc = &discordRPC{}

// init registers the plugin capabilities
func init() {
	scrobbler.Register(&discordPlugin{})
	scheduler.Register(&discordPlugin{})
	websocket.Register(rpc)
}

// getConfig loads the plugin configuration.
func getConfig() (clientID string, users map[string]userConfig, err error) {
	clientID, ok := pdk.GetConfig(clientIDKey)
	if !ok || clientID == "" {
		pdk.Log(pdk.LogWarn, "missing ClientID in configuration")
		return "", nil, nil
	}

	// Get the users array from config
	usersJSON, ok := pdk.GetConfig(usersKey)
	if !ok || usersJSON == "" {
		pdk.Log(pdk.LogWarn, "no users configured")
		return clientID, nil, nil
	}

	// Parse the JSON array
	var userConfigs []userConfig
	if err := json.Unmarshal([]byte(usersJSON), &userConfigs); err != nil {
		pdk.Log(pdk.LogError, fmt.Sprintf("failed to parse users config: %v", err))
		return clientID, nil, nil
	}

	if len(userConfigs) == 0 {
		pdk.Log(pdk.LogWarn, "no users configured")
		return clientID, nil, nil
	}

	// Build the users map
	users = make(map[string]userConfig)
	for _, uc := range userConfigs {
		if uc.Username != "" && uc.Token != "" {
			users[uc.Username] = uc
		}
	}

	if len(users) == 0 {
		pdk.Log(pdk.LogWarn, "no valid users configured")
		return clientID, nil, nil
	}

	return clientID, users, nil
}

// ============================================================================
// Scrobbler Implementation
// ============================================================================

// IsAuthorized checks if a user is authorized for Discord Rich Presence.
func (p *discordPlugin) IsAuthorized(input scrobbler.IsAuthorizedRequest) (bool, error) {
	_, users, err := getConfig()
	if err != nil {
		return false, fmt.Errorf("failed to check user authorization: %w", err)
	}

	_, authorized := users[input.Username]
	pdk.Log(pdk.LogInfo, fmt.Sprintf("IsAuthorized for user %s: %v", input.Username, authorized))
	return authorized, nil
}

// NowPlaying is a no-op — playback state is handled by PlaybackReport.
func (p *discordPlugin) NowPlaying(_ scrobbler.NowPlayingRequest) error {
	return nil
}

// Scrobble handles scrobble requests (no-op for Discord).
func (p *discordPlugin) Scrobble(_ scrobbler.ScrobbleRequest) error {
	// Discord Rich Presence doesn't need scrobble events
	return nil
}

// PlaybackReport handles playback state reports from Navidrome.
func (p *discordPlugin) PlaybackReport(input scrobbler.PlaybackReportRequest) error {
	pdk.Log(pdk.LogDebug, fmt.Sprintf("PlaybackReport request: %s", formatRequest(input)))

	switch input.State {
	case statePlaying:
		// Playback resumed, so cancel any pending pause timeout.
		if err := cancelPauseTimeout(input.Username); err != nil {
			return err
		}

		return p.handlePlayingOrPaused(input)

	case statePaused:
		return p.handlePlayingOrPaused(input)

	case stateStopped, stateExpired:
		// Playback ended completely, so the pause timeout is no longer relevant.
		if err := cancelPauseTimeout(input.Username); err != nil {
			return err
		}

		return p.handleStopped(input)

	default:
		return nil
	}
}

func formatRequest(input scrobbler.PlaybackReportRequest) string {
	return fmt.Sprintf(
		"state=%s user=%s track=%q artist=%q pos=%dms rate=%.1f player=%s",
		input.State,
		input.Username,
		input.Track.Title,
		input.Track.Artist,
		input.PositionMs,
		input.PlaybackRate,
		input.PlayerName,
	)
}

func (p *discordPlugin) handlePlayingOrPaused(input scrobbler.PlaybackReportRequest) error {
	paused := input.State == statePaused

	pdk.Log(
		pdk.LogInfo,
		fmt.Sprintf(
			"Setting presence for user %s, track: %s (paused=%v)",
			input.Username,
			input.Track.Title,
			paused,
		),
	)

	clientID, userConfig, err := connectUser(input.Username)
	if err != nil {
		return err
	}

	activityName, statusDisplayType := resolveActivityName(input.Track)

	spotifyURL, artistSearchURL := resolveSpotifyLinks(input.Track)

	rate := input.PlaybackRate
	if rate <= 0 {
		rate = 1.0
	}

	// Convert track-time position to wall-clock elapsed time
	wallElapsedMs := int64(float64(input.PositionMs) / rate)
	wallDurationMs := int64(float64(int64(input.Track.Duration)*1000) / rate)

	ts := activityTimestamps{
		Start: input.Timestamp*1000 - wallElapsedMs,
		End:   input.Timestamp*1000 - wallElapsedMs + wallDurationMs,
	}

	assets := activityAssets{
		LargeImage: getImageURL(input.Username, input.Track),
		LargeText:  input.Track.Album,
		LargeURL:   spotifyURL,
	}

	if paused {
		// While paused, show the paused state in Discord.
		ts = activityTimestamps{
			Start: input.Timestamp * 1000,
		}

		assets.SmallImage = pauseIconURL
		assets.SmallText = "Paused"

		// Start the two-minute timeout only if one isn't already active.
		if err := schedulePauseTimeout(input.Username); err != nil {
			return err
		}
	}

	return rpc.sendActivity(
		clientID,
		input.Username,
		userConfig.Token,
		activity{
			Application:       clientID,
			Name:              activityName,
			Type:              2,
			Details:           input.Track.Title,
			DetailsURL:        spotifyURL,
			State:             input.Track.Artist,
			StateURL:          artistSearchURL,
			StatusDisplayType: statusDisplayType,
			Timestamps:        ts,
			Assets:            assets,
		},
		userConfig.PresenceStatus,
		ts.Start,
	)
}

// ============================================================================
// Pause Timeout Handling
// ============================================================================

// pauseTimeoutScheduleID returns the unique scheduler ID used for a user's
// two-minute pause timeout.
func pauseTimeoutScheduleID(username string) string {
	return "discord-pause-timeout-" + username
}

// pauseTimeoutCacheKey returns the cache key used to remember that a
// pause timeout is already scheduled for this user.
func pauseTimeoutCacheKey(username string) string {
	return "discord.pause.timeout." + username
}

// schedulePauseTimeout starts the two-minute timeout if one isn't already active.
func schedulePauseTimeout(username string) error {
	cacheKey := pauseTimeoutCacheKey(username)

	// If a timeout is already scheduled, don't restart it.
	_, exists, err := host.CacheGetString(cacheKey)
	if err != nil {
		return fmt.Errorf("failed to check pause timeout state: %w", err)
	}

	if exists {
		return nil
	}

	scheduleID := pauseTimeoutScheduleID(username)

	_, err = host.SchedulerScheduleOneTime(
		pauseTimeoutSeconds,
		payloadPauseTimeout,
		scheduleID,
	)
	if err != nil {
		return fmt.Errorf("failed to schedule pause timeout for user %s: %w", username, err)
	}

	if err := host.CacheSetString(cacheKey, "scheduled", pauseTimeoutSeconds+30); err != nil {
		// Best effort cleanup if recording the state fails.
		_ = host.SchedulerCancelSchedule(scheduleID)

		return fmt.Errorf("failed to store pause timeout state for user %s: %w", username, err)
	}

	pdk.Log(
		pdk.LogInfo,
		fmt.Sprintf(
			"Scheduled Discord presence timeout for user %s in %d seconds",
			username,
			pauseTimeoutSeconds,
		),
	)

	return nil
}

// cancelPauseTimeout cancels the pending two-minute pause timeout.
func cancelPauseTimeout(username string) error {
	cacheKey := pauseTimeoutCacheKey(username)
	scheduleID := pauseTimeoutScheduleID(username)

	_, exists, err := host.CacheGetString(cacheKey)
	if err != nil {
		return fmt.Errorf("failed to check pause timeout state: %w", err)
	}

	if !exists {
		return nil
	}

	if err := host.SchedulerCancelSchedule(scheduleID); err != nil {
		// The schedule may already have fired. We still remove the cache marker.
		pdk.Log(
			pdk.LogDebug,
			fmt.Sprintf(
				"Could not cancel pause timeout for user %s: %v",
				username,
				err,
			),
		)
	}

	if err := host.CacheRemove(cacheKey); err != nil {
		return fmt.Errorf("failed to clear pause timeout state for user %s: %w", username, err)
	}

	pdk.Log(
		pdk.LogDebug,
		fmt.Sprintf("Cancelled Discord pause timeout for user %s", username),
	)

	return nil
}

// handlePauseTimeout is called after a user has remained paused for two minutes.
func (p *discordPlugin) handlePauseTimeout(scheduleID string) error {
	// The schedule ID tells us which user's timeout fired.
	const prefix = "discord-pause-timeout-"

	if !strings.HasPrefix(scheduleID, prefix) {
		return fmt.Errorf("invalid pause timeout schedule ID: %s", scheduleID)
	}

	username := strings.TrimPrefix(scheduleID, prefix)
	cacheKey := pauseTimeoutCacheKey(username)

	// Remove the marker first. This also makes the callback effectively
	// one-shot if anything unexpected causes it to be invoked again.
	if err := host.CacheRemove(cacheKey); err != nil {
		pdk.Log(
			pdk.LogDebug,
			fmt.Sprintf(
				"Failed to clear pause timeout cache for user %s: %v",
				username,
				err,
			),
		)
	}

	pdk.Log(
		pdk.LogInfo,
		fmt.Sprintf(
			"User %s has been paused for %d seconds; clearing Discord presence",
			username,
			pauseTimeoutSeconds,
		),
	)

	clearErr := rpc.clearActivity(username)
	disconnectErr := rpc.disconnect(username)

	if clearErr != nil {
		return fmt.Errorf(
			"failed to clear activity after pause timeout: %w",
			clearErr,
		)
	}

	if disconnectErr != nil {
		return fmt.Errorf(
			"failed to disconnect from Discord after pause timeout: %w",
			disconnectErr,
		)
	}

	return nil
}

func (p *discordPlugin) handleStopped(input scrobbler.PlaybackReportRequest) error {
	pdk.Log(
		pdk.LogInfo,
		fmt.Sprintf("Clearing presence for user %s", input.Username),
	)

	clearErr := rpc.clearActivity(input.Username)
	disconnectErr := rpc.disconnect(input.Username)

	if clearErr != nil {
		return fmt.Errorf("failed to clear activity: %w", clearErr)
	}

	if disconnectErr != nil {
		return fmt.Errorf("failed to disconnect from Discord: %w", disconnectErr)
	}

	return nil
}

func connectUser(username string) (clientID string, config userConfig, err error) {
	clientID, users, err := getConfig()
	if err != nil {
		return "", userConfig{}, fmt.Errorf("failed to get config: %w", err)
	}

	if clientID == "" {
		return "", userConfig{}, fmt.Errorf("missing ClientID in configuration")
	}

	config, authorized := users[username]
	if !authorized {
		return "", userConfig{}, fmt.Errorf(
			"%w: user '%s' not authorized",
			scrobbler.ScrobblerErrorNotAuthorized,
			username,
		)
	}

	if err := rpc.connect(username, config.Token); err != nil {
		return "", userConfig{}, fmt.Errorf(
			"failed to connect to Discord: %w",
			err,
		)
	}

	return clientID, config, nil
}

func resolveActivityName(track scrobbler.TrackInfo) (string, int) {
	activityNameOption, _ := pdk.GetConfig(activityNameKey)

	switch activityNameOption {
	case activityNameTrack:
		return track.Title, statusDisplayName

	case activityNameAlbum:
		return track.Album, statusDisplayName

	case activityNameArtist:
		return track.Artist, statusDisplayName

	case activityNameCustom:
		template, _ := pdk.GetConfig(activityNameTemplateKey)

		if template != "" {
			artists := track.Artist

			if len(track.Artists) > 0 {
				names := make([]string, len(track.Artists))

				for i, a := range track.Artists {
					names[i] = a.Name
				}

				artists = strings.Join(names, " • ")
			}

			r := strings.NewReplacer(
				"{track}", track.Title,
				"{artist}", track.Artist,
				"{artists}", artists,
				"{album}", track.Album,
			)

			return r.Replace(template), statusDisplayName
		}
	}

	return "Navidrome", statusDisplayDetails
}

func resolveSpotifyLinks(track scrobbler.TrackInfo) (string, string) {
	spotifyLinksOption, _ := pdk.GetConfig(spotifyLinksKey)

	if spotifyLinksOption != "true" {
		return "", ""
	}

	return resolveSpotifyURL(track), spotifySearchURL(track.Artist)
}

// ============================================================================
// Scheduler Callback Implementation
// ============================================================================

// OnCallback handles scheduler callbacks.
func (p *discordPlugin) OnCallback(input scheduler.SchedulerCallbackRequest) error {
	pdk.Log(
		pdk.LogDebug,
		fmt.Sprintf(
			"Scheduler callback: id=%s, payload=%s, recurring=%v",
			input.ScheduleID,
			input.Payload,
			input.IsRecurring,
		),
	)

	switch input.Payload {
	case payloadHeartbeat:
		if err := rpc.handleHeartbeatCallback(input.ScheduleID); err != nil {
			return err
		}

	case payloadPauseTimeout:
		if err := p.handlePauseTimeout(input.ScheduleID); err != nil {
			return err
		}

	default:
		pdk.Log(
			pdk.LogWarn,
			fmt.Sprintf(
				"Unknown scheduler callback payload: %s",
				input.Payload,
			),
		)
	}

	return nil
}

func main() {}
