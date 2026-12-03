# copy-chain

`copy-chain` is a standalone CLI that runs on your home machine and sends two sequential requests to the existing `/invoke` API:

1. The Aliyun FC copy service copies `src_prefix/src_suffix` → `relay_prefix/relay_suffix`.
2. A locally running copy service copies `relay_prefix/relay_suffix` → `dest_prefix/dest_suffix`.

Each image entry supports either format:

- `[src_suffix, dest_suffix]`: the relay suffix defaults to the source suffix. This preserves the original config format.
- `[src_suffix, relay_suffix, dest_suffix]`: the source, relay, and final destination can each use a different name or tag.

An empty relay or destination suffix defaults to the source suffix.

## Usage

Start the existing copy server with `go run main.go`. Then, from the repository root:

```bash
mkdir -p dist
go build -o dist/copy-chain ./cmd/copy-chain
cp copy-chain.example.json copy-chain.json
# Edit copy-chain.json, then:
./dist/copy-chain -config copy-chain.json
```

## Configuration

```json
{
  "relay_invoke_url": "https://your-aliyun-fc-endpoint/invoke",
  "local_invoke_url": "http://127.0.0.1:8080/invoke",
  "src_prefix": "docker.io",
  "relay_prefix": "myregistry.com/tools",
  "dest_prefix": "gitea.lan/tools",
  "images": [
    ["nginx:v1", "nginx-copy:test123", "nginx:test123"]
  ],
  "max_concurrent": 3,
  "src_user": "",
  "src_pwd": "",
  "relay_user": "aliyun_acr_username",
  "relay_pwd": "aliyun_acr_password",
  "dest_user": "gitea_username",
  "dest_pwd": "gitea_password"
}
```

The example above copies:

```text
docker.io/nginx:v1
  → myregistry.com/tools/nginx-copy:test123
  → gitea.lan/tools/nginx:test123
```

| Field | Description |
|-------|-------------|
| `relay_invoke_url` | Full URL of the Aliyun FC `/invoke` endpoint used for the first hop |
| `local_invoke_url` | Full URL of the local/LAN `/invoke` endpoint used for the second hop |
| `src_prefix` | Source registry + namespace prefix |
| `relay_prefix` | Aliyun registry + namespace prefix used as the intermediate location |
| `dest_prefix` | Gitea registry + namespace prefix |
| `images` | Array of `[src_suffix, dest_suffix]` or `[src_suffix, relay_suffix, dest_suffix]` entries. Empty relay and destination suffixes default to the source suffix. |
| `max_concurrent` | Concurrent image-part transfer jobs within each active image copy, forwarded to both requests (default: 3) |
| `src_user`, `src_pwd` | Source registry credentials (optional) |
| `relay_user`, `relay_pwd` | Aliyun registry credentials, used as destination credentials for hop 1 and source credentials for hop 2 |
| `dest_user`, `dest_pwd` | Gitea registry credentials (optional) |

The CLI logs each hop's start, elapsed request time, and per-image results. The second hop starts only if every image in the first hop succeeds; any failed image results in a non-zero exit. Detailed layer transfer progress is available in the copy servers' logs.
