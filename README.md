# ModelHub

[![Test](https://github.com/jesses-dev/modelhub/actions/workflows/test.yml/badge.svg)](https://github.com/jesses-dev/modelhub/actions/workflows/test.yml)
![coverage](https://raw.githubusercontent.com/agent/modelhub/refs/heads/badges/.badges/main/coverage.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/jesses-dev/modelhub)](https://goreportcard.com/report/github.com/jesses-dev/modelhub)
![Libraries.io dependency status for GitHub repo](https://img.shields.io/librariesio/github/agent/modelhub)

![GitHub Downloads (all assets, all releases)](https://img.shields.io/github/downloads/agent/modelhub/total)
![GitHub Release](https://img.shields.io/github/v/release/agent/modelhub)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/agent/modelhub)
![GitHub Release Date](https://img.shields.io/github/release-date/agent/modelhub)

TUI for browsing LLM pricing, capabilities, and benchmarks — sourced from Bifrost, models.dev, and Artificial Analysis.

![ModelHub](modelhub.gif)

## Install

### Apt (Preferred)

```shell
curl -s https://packagecloud.io/install/repositories/jesses-dev/modelhub/script.deb.sh | sudo bash
sudo apt-get install modelhub
```

### Yum (Preferred)

```shell
curl -s https://packagecloud.io/install/repositories/jesses-dev/modelhub/script.rpm.sh | sudo bash
sudo yum install modelhub
```

### Binary (eget)

```shell
curl https://zyedidia.github.io/eget.sh | sh
sudo mv eget /usr/local/bin
sudo eget agent/modelhub --to /usr/local/bin --asset=tar.gz
```

### Via Go

```shell
go install github.com/jesses-dev/modelhub/cmd/modelhub@latest
```

## Usage

```shell
modelhub
```

### Controls

| Key | Action |
|-----|--------|
| `↑/↓` | Navigate rows |
| `PgUp/PgDn` | Page up/down |
| `Home/End` | Jump to top/bottom |
| `/` | Search |
| `s` | Sort column |
| `f` | Filter by provider |
| `Enter` | View model details |
| `Esc` | Back / Clear |
| `r` | Refresh data |
| `q` / `Ctrl+C` | Quit |

### Settings

| Env Var | Description |
|---------|-------------|
| `AA_API_KEY` | Artificial Analysis API key (for benchmarks) |

## Build

```shell
go mod download
go build -o ./build ./cmd/modelhub
./build/modelhub
```
