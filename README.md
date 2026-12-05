# Discord Rich Presence for Navidrome

[![Build](https://github.com/RayneYoruka/discord-rich-presence-plugin/actions/workflows/build.yml/badge.svg?branch=dev)](https://github.com/RayneYoruka/discord-rich-presence-plugin/actions)
[![Latest Release](https://img.shields.io/github/v/release/RayneYoruka/discord-rich-presence-plugin)](https://github.com/RayneYoruka/discord-rich-presence-plugin/releases)

A Navidrome plugin that displays your currently playing music as a Discord Rich Presence activity.

Show your track, artist, album artwork, and playback progress on your Discord profile while listening through Navidrome.

**For Navidrome 0.61.x, use [plugin v1.0.0](https://github.com/navidrome/discord-rich-presence-plugin/releases/tag/v1.0.0).**

## Preview

![Discord Rich Presence preview](https://raw.githubusercontent.com/RayneYoruka/discord-rich-presence-plugin/dev/.github/ss-richpresence.webp)

![Discord Rich Presence preview](https://raw.githubusercontent.com/RayneYoruka/discord-rich-presence-plugin/dev/.github/ss-config.webp)


## Features

- Displays the currently playing track, artist, and album.
- Shows album artwork in Discord.
- Displays playback progress with elapsed and remaining time.
- Updates when tracks change.
- Handles playback pause, resume, and stop.
- Supports multiple Navidrome users, each with their own Discord configuration.
- Configurable activity name and custom templates.
- Optional Cover Art Archive artwork retrieval.
- Optional Spotify link-through.
- Uses Navidrome's native signed artwork URLs instead of uploading artwork to a third-party file host.
- Supports a public artwork URL when Navidrome is accessed through a private or local address.

## Requirements

- A working Navidrome installation with plugin support.
- A Discord application and its Client ID.
- A Discord user token for each configured user.

## Installation

1. Download the latest `.ndp` package from the [Releases page](https://github.com/RayneYoruka/discord-rich-presence-plugin/releases).
2. Open Navidrome's plugin settings.
3. Install the downloaded plugin package.
4. Configure the plugin and save your settings.

Alternatively, place the `.ndp` package in your Navidrome plugins directory and restart Navidrome if required by your installation.

## Configuration

The plugin configuration is available through Navidrome's plugin settings.

| Setting | Description |
|---|---|
| **Discord Application Client ID** | Client ID from your Discord Developer Application. |
| **Activity Name Display** | Choose `Default`, `Track`, `Album`, `Artist`, or `Custom`. |
| **Custom Activity Name Template** | Template used when `Custom` is selected. |
| **Use artwork from Cover Art Archive** | Attempts to retrieve artwork using MusicBrainz IDs. Disabled by default. |
| **Public Server URL** | Optional public HTTP(S) URL used for Discord artwork retrieval. |
| **Enable Spotify link-through** | Makes the track title or artwork link to the corresponding Spotify page. Disabled by default. |
| **User Configurations** | Navidrome username, Discord token, and Discord presence status for each user. |

### Custom activity template

When `Custom` is selected, the activity name can use these placeholders:

| Placeholder | Value |
|---|---|
| `{track}` | Track title |
| `{artist}` | Artist |
| `{artists}` | Artists |
| `{album}` | Album |

The default template is:

```text
{artist} - {track}
```

### User presence status

Each configured user can choose a Discord presence status:

- Online
- Idle
- Do Not Disturb

## Artwork

The plugin uses the following artwork priority:

1. **Cover Art Archive:** When enabled, the plugin attempts to retrieve artwork using the track's MusicBrainz release ID or release-group ID.
2. **Navidrome artwork:** If Cover Art Archive artwork is unavailable or disabled, the plugin uses Navidrome's generated, signed track artwork URL.
3. **Default artwork:** If track artwork cannot be processed, the plugin attempts to use the Navidrome logo.

Artwork URLs are processed through Discord's External Assets API and converted into Discord-compatible `mp:` references. This allows Discord to display artwork without requiring the plugin to upload music artwork to a separate file-hosting service.

### Public Server URL

Navidrome's generated artwork URLs may contain a private hostname or an address that Discord cannot reach.

The optional **Public Server URL** setting allows you to provide an externally reachable HTTP(S) origin for artwork retrieval.

For example:

```text
https://music.example.com
```

The plugin replaces only the scheme and host of the generated artwork URL. The original artwork path and query string, including Navidrome's signature, are preserved.

This setting affects artwork URLs only. Your Navidrome clients can continue connecting through a private or local address.

**Important:** Discord must be able to reach the configured public artwork endpoint without interactive authentication. Ensure your reverse proxy and network configuration permit Discord to retrieve the artwork.

## Building from source

### Requirements

- Go 1.25.0 or newer.
- Make.
- Zip.
- A WASI-compatible Go compiler, or TinyGo.

### Build commands

Run the following from the repository directory:

```bash
# Run tests
make test

# Build the WebAssembly plugin
make build

# Package the plugin
make package
```

The resulting package is:

```text
discord-rich-presence.ndp
```

The package contains the compiled `plugin.wasm` and `manifest.json`.

To remove generated build files:

```bash
make clean
```

## Credits

- Based on the original [Navidrome Discord Rich Presence plugin](https://github.com/navidrome/discord-rich-presence-plugin).
- **[vekvoid](https://github.com/vekvoid)** — contributed the per-user Discord presence status configuration in [PR #40](https://github.com/navidrome/discord-rich-presence-plugin/pull/40).
- Thanks to the Navidrome team and all contributors to the original project and its dependencies.

Maintained by [RayneYoruka](https://github.com/RayneYoruka).


## Warning

This plugin uses Discord user tokens to establish Rich Presence connections. Discord's policies restrict the use of user tokens outside approved applications.

Use this plugin at your own discretion. Keep your tokens private and never share your configuration or expose your tokens in logs, screenshots, or public repositories.
