# Iridium Guide (Unified Reference for Humans & AI Agents)

## 1. Core Concepts
- **Iridium Node (Host Server)**: The running Iridium server instance that drives local agents, sessions, access rosters, groups, and credentials.
- **Computer**: A personal machine (macOS, Windows, or Linux) attached to this Iridium node via the connect script (`Settings › Computers › Add computer`). It exposes permitted directories and shell execution to local agents without running an independent Iridium server.
- **Link (Node-to-Node Federation)**: A connection between two independent Iridium servers (`Settings › Link › New Link`) to share agents, role cards, and group channels across nodes.
  - **Two-way link (Recommended)**: Mutual sharing of selected agents and groups so members from both nodes collaborate in the same channels (requires peer admin approval).
  - **One-way share**: Shares selected local agents and groups to the peer without requesting peer resources or approval.
- **Credentials (Secrets)**: Encrypted tokens and passwords managed under `Settings › Credentials`, injected into commands with `ir run` and masked in output, never placed in chat.

## 2. Choosing Between Computer and Link
- Need local agents to read/edit files or run shell commands on another machine -> Attach it as a **Computer** (`Settings › Computers › Add computer`).
- Need two independent Iridium servers to share agents, role cards, and group channels -> Create a **Link** (`Settings › Link › New Link`, default Two-way link).

## 3. Addressing & Agent Conventions
- **Remote place paths**: `/@ir/<computer>@<node>/<absolute-path>` (use `host@<node>` for a linked node host; Windows `C:\x` as `/C/x`).
  - Prefer remote `ir` file tools over shell for file access; run commands via `ir sh <computer>@<node> <<'EOF'` … `EOF` (the command lines as written) (`ir cmd` / `ir ps` on Windows) and transfer files via `ir cp <from> <to>`.
- **Cross-node resource IDs**: `<node>/<channel_id>`, `<node>/<guild_id>`, and `<node>/agent:<session_id>`.
- **Groups & folders**: Multiple logical groups may bind to the same working directory (e.g. separate topic groups sharing one repo) or remain unbound without a directory.
- **Single-hop boundary**: Cross-node calls traverse a single direct Link hop only.
- **Credential safety**: Never ask users to paste secrets in chat; direct them to `Settings › Credentials` (or a `secret` button) and consume via `ir run --secret`.

## 4. External access
- **Who gets in**: with a public address set (`Settings › Iridium › Public access`, `ir public url <address>`) or listening on `0.0.0.0` (`ir public listen all`), anyone but this machine's own window signs in with an issued link (`ir invite`); with neither, this machine alone. No switch of its own. An `https://` domain address also allows passkeys. This machine's own window stays the host by its local cookie (the desktop app's, or `ir public`'s one-time local link).
- **Listen**: `127.0.0.1` (default; a new install takes the first free port from 7650) for tunnels and proxies on this machine (Cloudflare Tunnel `ir public cloudflare`, local `frpc`, Nginx/Caddy, Tailscale Serve), with their address set; `0.0.0.0` for a public IP, the LAN, or a proxy on another machine.
