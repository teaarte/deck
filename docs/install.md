# Installing deck: the details

The short way is in the [README](../README.md#get-started). This page has the rest: what you need, install by hand,
verifying the image, first steps, signing in, the phone and a server, what the container needs, the search and a
model server beside deck, Windows, the key of secrets, updating, snapshots and restoring one, moving deck, moving off
the built-in Tailscale, and deck without Docker.

## What you need first

One way for every machine: Docker with compose and deck's image, with Claude Code, Codex, Goose, uv and a browser
inside.

- **Linux:** [Docker Engine](https://docs.docker.com/engine/install/) with the compose plugin, your user in the group
  `docker` ([how](https://docs.docker.com/engine/install/linux-postinstall/)).
- **Mac:** [OrbStack](https://orbstack.dev) or Docker Desktop.
- **Windows:** Docker Desktop with WSL 2 (not tried yet, see [Windows](#windows)).

Run the install line as your user, not with `sudo` (under `sudo` it would put deck in root's home, `/root/deck`):

```bash
curl -fsSL https://raw.githubusercontent.com/teaarte/deck/master/install.sh | sh
```

It puts deck in `~/deck` (`DECK_DIR` for another folder), loads the AppArmor profile where the host has AppArmor
(`sudo` asks once, for that alone), makes the [key of secrets](#the-key-of-secrets) `deck.key` when it is missing,
starts deck and prints a link that pairs your device. On a fresh server, write `.env` first
([on a server](#on-a-server)). deck restarts with Docker and the machine; its data and the agents' logins stay in the
volume `deck`. Its settings are the file `.env` beside `compose.yaml`; the installer keeps an existing one.

**Memory and processes.** The container runs at most 4096 processes. Its memory has a ceiling only when you set one,
such as `DECK_MEM_LIMIT=6g` in `.env`; past it a process in deck's container is killed (deck itself maybe, and Docker
starts it again), not the host's other services. A deck that stops answering shows as `unhealthy` in
`docker compose ps`.

**What it holds, what you add.** The image carries deck and the programs its work runs: the CLIs of Claude Code, Codex
and Goose, Python with uv, Node, ffmpeg, git and Chromium. Beside it in `compose.yaml` runs
[SearXNG](https://docs.searxng.org), the web search of the agents ([below](#the-search-beside-deck)). Models are not in
it: in Settings → Models you add an account — sign in to a Claude or ChatGPT subscription, or give an OpenRouter key,
or a free key of Groq or NVIDIA — and Deki proposes which model takes each kind of work. A model of your own hardware
is a ready open-source server ([below](#a-model-server-beside-deck)); a server on your Mac comes through a
[node](node.md).

## Install by hand

```bash
mkdir deck && cd deck
v=$(curl -fsSLo /dev/null -w '%{url_effective}' https://github.com/teaarte/deck/releases/latest); v=${v##*/}   # the latest release
for f in compose.yaml seccomp.json deck-box.apparmor move-to-docker.sh; do curl -fsSLO https://raw.githubusercontent.com/teaarte/deck/$v/$f; done
# a host with AppArmor (Ubuntu, Debian), once: the profile the container runs under
sudo install -m644 deck-box.apparmor /etc/apparmor.d/deck-box && sudo apparmor_parser -r /etc/apparmor.d/deck-box
(umask 077; head -c 32 /dev/urandom | base64 > deck.key)   # the key of secrets; keep a copy apart
docker compose up -d
docker compose exec deck deck pair        # a link that pairs a device
```

### Verifying the image

The release workflow signs each image it pushes (the version and `latest`) with [cosign](https://docs.sigstore.dev),
keyless, by its own identity on GitHub. Before the first start, or after a pull, check that the image is deck's:

```bash
cosign verify ghcr.io/teaarte/deck:<version> \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github\.com/teaarte/deck/\.github/workflows/release\.yml@refs/tags/v'
```

It exits 0 only for an image that workflow signed at a tag `v*`.

## First steps

Open the link. In Settings → Models → Accounts, sign in to an agent (Codex shows a link and a code, Claude Code a
link whose page gives the code) or add a key. Set your time zone in Settings → Advanced → Limits: schedules and the
day of Today follow it. An empty deck offers to tell Deki what to do: describe a routine in the chat and Deki builds
the module, or add the starter module it offers as a draft. The models, agents and folders of your own computer reach
deck in the container through a [node](node.md).

## Signing in

There is no password and no owner token. A device pairs once by a link of `deck pair` (or of Settings → Devices → Pair
a device, with a QR code for a phone) and makes a passkey; the link works once, within ten minutes. A device that
cannot hold a passkey, such as a TV, shows a code that you approve in Settings → Devices. Settings → Devices lists
every device and passkey: revoking a device signs out that browser alone, revoking a passkey every browser that used
it. An answer that trusts for long — always to a right that reaches far, auto mode, enabling a draft, a new token, a
link that pairs a device, [«I checked it: trust»](architecture.md#rights-requests-and-trust) — takes a fresh touch of
the passkey; once, no and a revoke take none.

## The phone and other devices

**On this machine** deck is <http://deck.localhost:7700>: browsers treat `deck.localhost` as secure, so a passkey works
there without https. That address opens only on the machine deck runs on.

### On a server

Give deck its https address before you pair: add it to `~/deck/.env`, then run the install line (it keeps `.env`) or,
if deck runs already, `docker compose up -d` in `~/deck`; `docker compose exec deck deck pair` then prints the https
link first. With a domain, see [a server with a domain](#a-server-with-a-domain); without one, Tailscale gives the
address, below.

### From a phone, through Tailscale

From a phone and other devices deck needs https: your domain, or Tailscale on deck's machine and on the device.

1. Install Tailscale on the phone and on deck's machine and sign both in to one tailnet. On a Mac use the Tailscale
   app with its command line (the app's Settings → Install CLI); on a Linux server
   `curl -fsSL https://tailscale.com/install.sh | sh && sudo tailscale up --operator=$USER`.
2. On that machine: `tailscale serve --bg 7700` and `tailscale serve --bg --https=8443 7701` (if it asks, enable HTTPS
   in the Tailscale admin console); `tailscale serve status` shows the address, `https://<machine>.<tailnet>.ts.net`.
3. Put `DECK_DOMAIN=<machine>.<tailnet>.ts.net` in `~/deck/.env` (no `COMPOSE_PROFILES=domain`: Tailscale serves
   https, not Caddy) and run `docker compose up -d`.
4. `docker compose exec deck deck pair` and open the https link on the phone; it makes a passkey there. Add deck to the
   phone's home screen: pushes and sharing a link or a file into a module work as in a native app.

Behind `tailscale serve` every client reaches the container from the gateway of its docker network, so deck counts
the sign-in steps of them all as one address. deck takes X-Forwarded-For only from Caddy of `compose.yaml`
(`DECK_PROXY`, default `caddy`); without Docker it takes it from no address unless `-proxy` names one (such as
`-proxy 127.0.0.1` behind the host's own proxy).

## A server with a domain

On a Linux server (amd64 or arm64) with a domain name whose A/AAAA record points at it and ports 80, 443 and 8443
open in its firewall, add two lines to `~/deck/.env`; Caddy in the same compose then gets the HTTPS certificate and
serves deck at that name:

```bash
cd ~/deck
printf 'DECK_DOMAIN=deck.example.com\nCOMPOSE_PROFILES=domain\n' >> .env
docker compose up -d
docker compose exec deck deck pair     # the https link first; the deck.localhost one opens only on the server
```

The install line keeps an existing `.env`, so these lines may also come before it. Without
`COMPOSE_PROFILES=domain` Caddy does not start.

Custom blocks of modules come from a second origin, port 8443 of the domain. Where a network closes that port, give
them a second name of the server instead: point its A/AAAA record at the server too, add
`DECK_BLOCKS_DOMAIN=blocks.deck.example.com` to `.env` and run `docker compose up -d`. Caddy serves it on 443, and
deck (`-blocks`, `DECK_BLOCKS`) frames custom blocks from that name.

## What the container needs

Every program of a module runs in a box of its own inside the container, built by bubblewrap. For that `compose.yaml`
gives the container three lines, and nothing else is loosened:

- `seccomp=./seccomp.json` — Docker's default profile with `clone`, `unshare`, `mount`, `umount2` and `pivot_root`
  allowed;
- `systempaths=unconfined` — so a box mounts its own `/proc`;
- `apparmor=deck-box` — Docker's `docker-default` with `mount` and `pivot_root` allowed. A host without AppArmor
  ignores it; on a host with AppArmor where the profile is not loaded, Docker does not start the container and says
  the profile is not found.

Without these lines deck starts no foreign program, and Settings → Health says which line is missing. Docker Desktop
and SELinux hosts (Fedora, RHEL) are not tried yet.

## The search beside deck

`compose.yaml` runs [SearXNG](https://docs.searxng.org) as the service `searxng`, with its settings as a config of the
same file and no port of its own: only deck reaches it. The first run gives deck the account `searxng`
(`http://searxng:8080`), its model of kind search and the assignment of search, unless a search was set up before;
then the agents' web search works with nothing to set up. When its engines do not answer, a search goes to the next
one you assign. To go without SearXNG, remove its assignment in Settings → Models and turn the service off in
`compose.override.yaml` (`services: {searxng: {profiles: [off]}}`). deck without Docker has no such service: ask Deki
to set SearXNG up, or point the account `searxng` at one you run.

## A model server beside deck

deck runs no model itself: a model of your own hardware is a ready open-source server (Ollama, llama.cpp, whisper.cpp,
LocalAI). Add it as a service to `compose.override.yaml` beside `compose.yaml` (an update downloads `compose.yaml`
again; the override stays), such as

```yaml
services:
  ollama:
    image: ollama/ollama
    volumes: [ollama:/root/.ollama]
volumes:
  ollama:
```

then `docker compose up -d` and, in Settings → Models → Accounts, add your server at the address of the service name,
`http://ollama:11434/v1`, marked local. Its weights stay in the server's own volume, not in deck's. A server on
another machine comes through a [node](node.md) or by its address on the local network.

## Windows

Not tried yet: GitHub's Windows runners do not run Linux containers, so no test covers it. Install Docker Desktop
with the WSL 2 backend, download the files of [install by hand](#install-by-hand) into a folder (`curl.exe` in
PowerShell, or in WSL) and run `docker compose up -d` there, skipping the AppArmor step. deck works when Settings →
Health shows the box `ok`, a script of a starter module runs, and the link of `docker compose exec deck deck pair`
pairs at http://deck.localhost:7700 in Edge or Chrome.

## The key of secrets

The API keys of accounts and the secrets of modules lie in deck's volume sealed (AES-256-GCM) by a key kept outside
it, so a copy of the volume or a snapshot does not reveal them. The logins of the CLIs stay plain files the CLIs read.

- **Where it is.** With Docker, `deck.key` beside `compose.yaml` (`~/deck/deck.key`), which `compose.yaml` mounts
  read-only and names by `DECK_SECRETS_KEY_FILE`. Without Docker, `~/.config/deck/secrets.key`, or the file
  `DECK_SECRETS_KEY_FILE` names; never inside deck's folder (`DECK_HOME`), where deck refuses it.
- **Making it.** The install line makes it (mode 600) when it is missing; it never makes a new one over sealed
  secrets. By hand: `deck key` (or `deck key <path>`), or `(umask 077; head -c 32 /dev/urandom | base64 > deck.key)`.
  Without a readable key deck does not start, and its log says why and the command that makes one. When `deck.key` is
  a folder, Docker made it on a start without the key: `rmdir deck.key`, then make the key.
- **Keeping it.** Keep a copy apart from deck's machine and its backups, such as in a password manager. **A lost key
  loses the secrets**: deck starts with a new one, and every key and secret is set again.
- **Moving deck** to another machine takes the key with the snapshot or the volume.

On macOS without Docker the CLIs of Claude Code and Codex run outside deck's box, as you, and can read the key's file.

v0.3.2 kept its secrets plain. The first start of v0.4.1 seals them and keeps them plain in
`state/backups/secrets-<time>.tar.gz`, to go back to v0.3.2 (the health row `snapshot:plain` names it). That file
reveals them as a copy of the volume would, so once the new deck runs well, delete it:
`docker compose exec deck rm /var/lib/deck/state/backups/secrets-<time>.tar.gz` (without Docker, `rm` it in
`DECK_HOME/state/backups`).

## Updating

Run the install line again. It pulls the image, downloads `compose.yaml`, `seccomp.json`, `deck-box.apparmor` and
`move-to-docker.sh` of that release, makes the key when it is missing, and restarts deck. It asks before replacing a
running deck; without a terminal, set `DECK_YES=1`. When a release is out, Settings → Advanced says so.

By compose alone, in `~/deck`: download those files of the release (as in [install by hand](#install-by-hand)), make
`deck.key` if it is missing, then `docker compose pull && docker compose up -d`.

On start, deck migrates its database and the stored manifests, keeping the base as it was in
`state/backups/update-<time>.tar.gz`. An older image refuses to start on the migrated base until that snapshot is back
([restoring a snapshot](#restoring-a-snapshot)).

- **From v0.3.2 or later** deck updates with its data: modules and their records, secrets, documents, the logins of
  the CLIs and paired devices (a test updates the released image and binary of every release from v0.3.2).
- **From before v0.3.2.** Such a base is refused at start, before anything touches it, with the advice in the log.
  Update to v0.3.2 first, start it once, then update on.
- **To v0.4.2 from v0.4.1** nothing is done by hand; what changed: [its notes](releases/v0.4.2.md).
- **To v0.4.3 from v0.4.2** nothing is done by hand; a term of keeping set for one module is removed, and the module
  follows deck's terms; what changed: [its notes](releases/v0.4.3.md).
- **A deck on the built-in Tailscale** moves off it first: [moving off the built-in Tailscale](#moving-off-the-built-in-tailscale).
- **The image `deck:local`, built from a checkout:** [from a checkout](#from-a-checkout).
- **A released binary:** Settings → Advanced → **Update** ([without Docker](#without-docker)).

Before a big update, keep a snapshot (below): an older deck is not tested on a base a newer one migrated.

## Snapshots

deck keeps its snapshots in its volume, `state/backups/`: `deck-<time>.tar.gz` daily and by hand (Files → Snapshots →
Take a snapshot, or `deck.snapshot_create`), `deleted-<time>.tar.gz` before a module is deleted, and
`update-<time>.tar.gz`, the base before a newer deck migrated it. All snapshots together stay within a budget, the
oldest daily ones going first: 2 GB by default; `DECK_SNAPSHOT_BUDGET=4g` in `.env` sets it (digits with an optional
`k`, `m` or `g`; deck refuses to start on any other value). Data files past half the budget are not in a snapshot.

## Restoring a snapshot

To go back to the older image, put back the base of the last `update-` snapshot, with deck stopped:

```bash
cd ~/deck && docker compose stop deck
docker compose run --rm --no-deps --user deck --entrypoint ls deck /var/lib/deck/state/backups   # the newest update-<time>.tar.gz
docker compose run --rm --no-deps --user deck --entrypoint sh deck -c 'cd /var/lib/deck &&
  rm -f state/deck.db state/deck.db-wal state/deck.db-shm && tar -xzf state/backups/update-<time>.tar.gz state/deck.db'
```

v0.3.2 reads no sealed secret. Put them back from the newest `secrets-<time>.tar.gz` the same way:

```bash
docker compose run --rm --no-deps --user deck --entrypoint sh deck -c 'cd /var/lib/deck &&
  rm -rf state/secrets state/keys && tar -xzf state/backups/secrets-<time>.tar.gz --exclude state/deck.db'
```

Then name the older image in `compose.override.yaml` (create it if there is none), under `services:` → `deck:` the
line `image: ghcr.io/teaarte/deck:<older version>`, and run `docker compose up -d`. Run these as the user `deck`, as
above: as root the files would be root's and deck could not open its base. Back on the newest image, remove that line
`image` before the install line runs again.

What deck wrote to its base after that update is gone; stored files and data folders stay as they are. A daily
snapshot goes back the same way, with its `state/files` and `work/projects/*/data` too (`tar -xzf <snapshot>` in
`/var/lib/deck`). Without Docker the same steps run in `~/.deck2` (or `DECK_HOME`) with deck stopped.

A binary that updated itself goes back by itself: when the new binary migrated the base and fell before it served, the
next start puts back the base of that update's snapshot and runs the binary before the update.

## Moving deck to another machine

The same steps bring deck up on a new machine when the old one died, and move it between a computer and a server either
way. deck moves by a snapshot and the [key of secrets](#the-key-of-secrets): the snapshot holds the base (modules,
their records and documents, devices and their sessions, passkeys), the stored files, the data folders of the modules
and the secrets sealed. The key is never in a snapshot; without the same key deck does not start on the moved base and
says the key does not match. The logins of the CLIs are not in a snapshot either: sign in again in Settings → Models.

1. **On the old machine**, take a snapshot (Files → Snapshots) or pick the newest daily one, stop deck and copy out the
   snapshot and `deck.key`:

   ```bash
   cd ~/deck && docker compose exec deck ls /var/lib/deck/state/backups     # the newest deck-<time>.tar.gz
   docker compose stop deck
   docker compose cp deck:/var/lib/deck/state/backups/deck-<time>.tar.gz .
   ```

   A dead machine: take the newest snapshot of its volume or of a backup of it, and the copy of the key kept apart.
2. **On the new machine**, put `deck.key` in `~/deck` before the install line runs (it makes a new key only when there
   is none), then install with the same `.env`, and stop deck.
3. **Put the snapshot in** deck's volume, as the user `deck`, and start:

   ```bash
   cd ~/deck && docker compose stop deck
   docker compose run --rm --no-deps --user deck -v "$PWD/deck-<time>.tar.gz:/snapshot.tar.gz:ro" --entrypoint sh deck -c \
     'cd /var/lib/deck && rm -f state/deck.db state/deck.db-wal state/deck.db-shm && tar -xzf /snapshot.tar.gz'
   docker compose up -d
   ```

   Without Docker: stop deck, unpack the snapshot into an empty `DECK_HOME` (`tar -xzf deck-<time>.tar.gz -C ~/.deck2`)
   and start deck with the key at `~/.config/deck/secrets.key` or `DECK_SECRETS_KEY_FILE`.
4. **The address.** A passkey belongs to deck's domain. Keep the same address — the same `DECK_DOMAIN` with its record
   pointed at the new machine, or the same name on the tailnet — and the devices sign in as before. At a new address,
   pair each device again with `docker compose exec deck deck pair`, then revoke the old devices in Settings → Devices.

A whole copy of the volume moves the same way and also carries the logins of the CLIs; it still needs the same key.
Once deck works on the new machine, stop the old one for good (`docker compose down` there): two decks with one base
would both run its schedules.

## Moving from deck without Docker

A deck that ran as a binary (`~/.deck2`) moves into the volume whole: its data, devices and passkeys, secrets, the
homes of the CLIs.

1. Stop that deck and keep a copy of its folder: `cp -a ~/.deck2 ~/.deck2-backup-$(date +%F)`.
2. Beside `compose.yaml`, run `sh move-to-docker.sh ~/.deck2`. Run again, it brings the folder over anew.
3. Its secrets open only with its key: put that key in place of `deck.key` beside `compose.yaml`
   (`cp ~/.config/deck/secrets.key ~/deck/deck.key`), then `docker compose up -d` and sign in at
   <http://deck.localhost:7700> with the same devices.
4. deck in the container sees no folder and no model of the machine: pair a [node](node.md) on it, set **Node** of the
   accounts at `127.0.0.1`, and in each module's settings, Access, add its folders again on the node.

To go back, `docker compose down` and start the old binary on `~/.deck2`, which the move leaves as it was.

## Moving off the built-in Tailscale

deck no longer joins your tailnet itself. From v0.4.1 it has no `-tailscale` flag: a deck started with it refuses to
start (`flag provided but not defined: -tailscale`), and `DECK_TAILSCALE` does nothing. Do this before updating a deck
that was on the tailnet:

1. Unless the server has its domain with Caddy, do steps 1–4 of
   [from a phone, through Tailscale](#from-a-phone-through-tailscale).
2. Remove `DECK_TAILSCALE` from `.env` (or `-tailscale` from deck's command) and run `docker compose up -d`.
3. Remove the machine `deck` in the Tailscale admin console (Machines).

A binary of the tailnet build (`deck-<os>-<arch>-tailnet`) finds no update from v0.4.1 on, since releases publish
`deck-<os>-<arch>` only. Update it by hand once:

```bash
v=$(curl -fsSLo /dev/null -w '%{url_effective}' https://github.com/teaarte/deck/releases/latest); v=${v##*/}
curl -fsSLO "https://github.com/teaarte/deck/releases/download/$v/deck-<os>-<arch>"   # such as deck-linux-amd64
curl -fsSLO "https://github.com/teaarte/deck/releases/download/$v/release.json"
sha256sum deck-<os>-<arch>; grep -A2 '"deck-<os>-<arch>"' release.json   # the two sha256 match (shasum -a 256 on a Mac)
```

Stop deck, keep a copy of its folder, put the downloaded file in place of the old binary (`chmod +x`), and start it
without `-tailscale`. From then on it updates itself as [a released binary](#without-docker) does.

## From a checkout

`sh install.sh` in a checkout of deck pulls master when the checkout is on it, builds the image `deck:local` and runs
it in `~/deck`; its `compose.override.yaml` names that image (remove the line to go back to the published one). By
hand: `docker build --build-arg COMMIT=$(git rev-parse --short=12 HEAD) -t deck:local .`; without `COMMIT` a build
from a git worktree does not know its commit.

## Without Docker

For developing deck: macOS or Linux, Go 1.27.1 or later, Node.js 24 to build the web client, and at least one agent
CLI (`claude` or `codex`) or an ACP agent on a local model.

```bash
go generate ./web                       # the web client, after each pull
go build -o deck ./cmd/deck
./deck key                              # the key of secrets, once: ~/.config/deck/secrets.key
./deck                                  # prints http://deck.localhost:7700 and, until a device pairs, the link that pairs one
./deck pair                             # a link that pairs one more device, whether deck runs or not
DECK_HOME=/tmp/deckhome ./deck          # another data folder (default ~/.deck2)
./deck -addr 127.0.0.1:7700             # the listen address (default); the next port serves custom blocks
./deck -public https://deck.example.com -blocks https://blocks.deck.example.com  # custom blocks from a subdomain, not :8443
./deck -version                         # the version, commit and build
```

On a Mac without Docker deck runs scripts, MCP servers and ACP agents under `sandbox-exec`, and Claude Code and Codex
outside it, as you. Releases are on [GitHub](https://github.com/teaarte/deck/releases): `deck-darwin-arm64`,
`deck-linux-amd64`, `deck-linux-arm64` and the image `ghcr.io/teaarte/deck`.

**Updating a binary.** A released binary looks for a new release once a day; when one is out, Settings → Advanced
shows an **Update** button, which only the owner can press. deck downloads its build, checks it against
`release.json` and that file's ed25519 signature with the key built into it, takes a snapshot, puts the new binary in
place and restarts; the agents go on in their sessions. If the new version never gets as far as serving, the next
start goes back to the old one; if a signature or a sha256 does not match, deck stays as it is. A deck built from
source calls itself `dev`, offers no updates, and is updated with `git pull`, `go generate ./web` and `go build`.
