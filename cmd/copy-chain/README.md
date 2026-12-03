# copy-chain

`copy-chain` is a standalone CLI that runs on your home machine and sends two sequential requests to the existing `/invoke` API:

1. The Aliyun FC copy service copies `src_prefix/src_suffix` → `relay_prefix/src_suffix`.
2. A locally running copy service copies `relay_prefix/src_suffix` → `dest_prefix/dest_suffix`.

This keeps the relay naming predictable: the intermediate image always uses the source suffix. Set the destination suffix to rename the final Gitea image, or leave it empty (`""`) to reuse the source suffix.

## Usage

Run the commands below from the repository root.

Build the CLI once:

```bash
mkdir -p dist
go build -o dist/copy-chain ./cmd/copy-chain
```

The binary is written to the Git-ignored `dist/` directory. Rebuild it only when the CLI source changes; you can edit the JSON config without rebuilding.

Start the existing copy server on a machine that can reach the Gitea registry:

```bash
go run main.go
```

In another terminal, create and edit the local two-hop config:

```bash
cp copy-chain.example.json copy-chain.json
chmod 600 copy-chain.json
./dist/copy-chain -config copy-chain.json
```

The config contains literal registry credentials; keep the file secure.

## Configuration

```json
{
  "relay_invoke_url": "https://your-aliyun-fc-endpoint/invoke",
  "local_invoke_url": "http://127.0.0.1:8080/invoke",
  "src_prefix": "docker.io/example",
  "relay_prefix": "registry.cn-hongkong.aliyuncs.com/myproj",
  "dest_prefix": "gitea.lan/myproj",
  "images": [
    ["app:1.25", ""],
    ["worker:2.0", "jobs:2.0"]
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

| Field | Description |
|-------|-------------|
| `relay_invoke_url` | Full URL of the Aliyun FC `/invoke` endpoint used for the first hop |
| `local_invoke_url` | Full URL of the local/LAN `/invoke` endpoint used for the second hop |
| `src_prefix` | Source registry + namespace prefix |
| `relay_prefix` | Aliyun registry + namespace prefix used as the intermediate location |
| `dest_prefix` | Gitea registry + namespace prefix |
| `images` | Array of `[src_suffix, dest_suffix]` pairs; an empty destination suffix defaults to the source suffix |
| `max_concurrent` | Concurrent image-part transfer jobs within each active image copy, forwarded to both requests (default: 3) |
| `src_user`, `src_pwd` | Source registry credentials (optional) |
| `relay_user`, `relay_pwd` | Aliyun registry credentials, used as destination credentials for hop 1 and source credentials for hop 2 |
| `dest_user`, `dest_pwd` | Gitea registry credentials (optional) |

The CLI logs each hop's start, elapsed request time, and per-image results. The second hop starts only if every image in the first hop succeeds; any failed image results in a non-zero exit. Detailed layer transfer progress is available in the copy servers' logs.
