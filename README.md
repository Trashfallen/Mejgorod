# Mejgorod

[Русская версия](README.ru.md) | [Download for Windows x64](https://github.com/Trashfallen/Mejgorod/releases/latest) | [What's new in v0.2.12](https://github.com/Trashfallen/Mejgorod/releases/tag/v0.2.12)

Mejgorod is a Windows VPN client built on [mihomo](https://github.com/MetaCubeX/mihomo). Choose a profile and server on the home screen, then press the power button. Your profile decides which sites and apps use the VPN and which connect directly.

## Quick start

1. Download [Mejgorod-0.2.12.zip](https://github.com/Trashfallen/Mejgorod/releases/download/v0.2.12/Mejgorod-0.2.12.zip) and extract the entire `Mejgorod` folder. The archive includes the core and a short guide.
2. Run `Mejgorod.exe` on Windows 10 or 11 x64. Accept the administrator prompt so the app can create the TUN network interface.
3. On the home screen, open the profile list and choose a profile under "Новый из шаблона" (New from template). If you already have a mihomo or XKeen configuration, paste it into "Конфиг" (Config) and click "Сохранить" (Save).
4. If the profile has no servers, open "Серверы" -> "Импорт серверов" (Servers -> Import servers) and [add your servers](#importing-servers). The built-in templates contain no servers.
5. On first import, Mejgorod selects the first server. Check the selection on the home screen and press the power button. You can also connect and disconnect from the system tray.

Closing the window keeps the VPN running and reduces background polling. To quit, choose "Настройки" -> "Выйти" (Settings -> Quit) or use the tray menu.

**Updating.** If you already use Mejgorod, click "Обновить" (Update). The app downloads `Mejgorod.exe`, verifies its signature using `Mejgorod.exe.sig` and restarts. You can turn off startup update checks in Settings. Use "Обновить ядро" (Update core) to update mihomo separately.

## Importing servers

Open "Серверы" -> "Импорт серверов" -> "Ссылки и файлы" (Links and files). Paste one link per line or a YAML proxy block. A single list can contain multiple protocols. Click "Импортировать" (Import).

| Protocol | Accepted formats |
| --- | --- |
| VLESS | `vless://`, including TLS and REALITY |
| Hysteria 2 | `hy2://` or `hysteria2://`, including Salamander and port hopping |
| Trojan | `trojan://` |
| Shadowsocks | `ss://`, including SIP002 and legacy Base64 links |
| TUIC | `tuic://` with a v4 token or a v5 UUID and password |
| AnyTLS | `anytls://` |
| VMess | `vmess://` with a URI or Base64-encoded JSON |
| WireGuard | `wg://`, `wireguard://`, a `.conf` file or its contents |

Each server card shows the protocol, transport and address. Click the gear to edit the YAML. If installed, the core validates your changes before saving. Saving a manual edit replaces the original link with YAML. Edit servers defined in the profile itself on the Config tab.

### Subscriptions

1. Open "Импорт серверов" -> "Подписка" (Subscription), paste the URL and click "Найти серверы" (Find servers).
2. Clear the checkboxes for servers you want to skip and click "Импортировать выбранное" (Import selected).

Mejgorod accepts plain text or Base64 link lists and mihomo/Clash configurations with a `proxies:` block. It refreshes subscriptions at startup. Click "Обновить" next to a subscription to refresh it manually. If the download fails, the previous servers stay available.

If certificate verification fails, compare the SHA-256 fingerprint with your provider over a separate trusted channel before confirming. Import saves it only for that subscription. If the certificate changes, preview the same URL again and verify the new fingerprint. Pinned subscriptions require a direct HTTPS URL without redirects or an HTTPS proxy.

**A subscription refresh replaces manual edits with the provider's settings.** To keep a custom version, import the server link separately under Links and files.

### WireGuard

Under Links and files, click "WireGuard .conf", select a file up to 1 MB and click "Импортировать".

- `[Interface]` requires `PrivateKey` and `Address`. Supply up to one IPv4 and one IPv6 address. Use only IP addresses in `DNS`.
- Each `[Peer]` requires `PublicKey`, `Endpoint` and `AllowedIPs`. If you set `PersistentKeepalive`, use the same value for every peer.
- The importer skips wg-quick commands and system routes. Profile rules determine which traffic uses the VPN.

## Profiles and routing

| Built-in template | Traffic sent through the VPN |
| --- | --- |
| Selective VPN | Selected service groups. Other traffic goes directly (`MATCH,DIRECT`) |
| VPN with Russian destinations routed directly | Defaults to `PROXY`. Russian sites, Russian IP addresses and IP lookup services go directly. Individual services have their own rules |
| VPN without exceptions | All traffic through the `PROXY` group (`MATCH,PROXY`) |

Place your own `.yaml` templates in the `templates` folder next to the executable. Choosing a template on the home screen creates a separate profile. The "Шаблон" (Template) button on the Config tab replaces the text in the current editor.

On the "Шаблоны" (Templates) tab, drag services between "Через VPN" (Via VPN) and "Напрямую" (Direct). Click a group to select a specific server. Use "+" to add a site or program. Mejgorod looks up MetaCubeX domain lists for sites and creates `PROCESS-NAME` rules for apps. You can set routes before connecting. To check a profile, choose "Конфиг" -> "Проверить" (Check). If the core reports a line number, click "Перейти к строке" (Go to line).

## Logs and diagnostics

| Task | On the "Логи" (Logs) tab |
| --- | --- |
| Find an error | Select a level and enter a search term. Common errors include troubleshooting hints in Russian |
| Copy an entry | Hover over a row and click the copy icon. "Копировать" (Copy) copies all rows matching the filters |
| Save matching entries | Select `.log` or `.txt` and click "Сохранить логи" (Save logs). The search and level filters apply |
| Create a report | Click "Диагностика ZIP" (Diagnostics ZIP). The archive includes up to 3,000 recent entries from the current log, regardless of filters, and an app and core summary |
| Manage files | Open "Автосохранение" (Autosave). Logging to `data/logs` is on by default, with a 7-day retention period and a 20 MB limit across all files |

Mejgorod removes older files when either limit is reached. Lower limits take effect immediately. "Очистить" (Clear) clears the current log and leaves saved files on disk.

**Before sharing a report**, check IP addresses, domains and application names. Mejgorod masks passwords, keys and links it recognizes. The ZIP excludes configuration and settings files.

## Data and configuration

Mejgorod stores its data in `data` next to the executable. Keep `data` and `templates` private because they can contain keys and subscription URLs. Starting with Windows requires a dedicated folder that the app can protect from writes by non-administrators.

The original profile lives in `data\profiles\<name>.yaml`. When starting the core, Mejgorod creates a runtime copy in `data\home\config.yaml`.

- It comments out `redir-port`, `tproxy-port`, `routing-mark` and `interface-name` to preserve line numbers for editor errors.
- It sets `allow-lan: false` and `external-controller: 127.0.0.1:<port>`. It changes `find-process-mode: off` to `strict` for `PROCESS-NAME` rules.
- It removes `listen` from `dns`, adds `tun` and disables IPv6 when the PC has no IPv6 connectivity.
- It excludes server addresses from TUN via `route-exclude-address`. Imported servers appear in the inline provider `mihomodesk`, which groups can use with `include-all: true`.

Routes added with "+" go at the top of the profile's own `rules` section. They take precedence over other rules. If you move the configuration to a router, remember that `PROCESS-NAME` rules depend on access to process names.

```yaml
rules:
  # Mejgorod: свои сайты и программы (вкладка «Группы»)
  - OR,((DOMAIN-SUFFIX,instagram.com),(RULE-SET,instagram@domain)),PROXY # desk: instagram.com
  - PROCESS-NAME,Telegram.exe,DIRECT # desk: Telegram.exe
  # Mejgorod: конец
```

Domain lists go at the end of `rule-providers`. Edit these sections through the UI because the app rewrites the blocks between the markers.

## Using a work VPN alongside Mejgorod

When Mejgorod detects Citrix Secure Access or CryptoPro NGate, the automatic routing mode under "Настройки" -> "TUN" -> "Маршруты" -> "Авто" switches to selective routing.

- TUN receives `fake-ip` destinations and subnets from `no-resolve` rules routed through the VPN.
- The work VPN's DNS resolves its internal domains. Its gateway and the server addresses bypass TUN.
- Mejgorod uses the `gvisor` stack for compatibility and reconnects when the work VPN connects or disconnects.

If another VPN goes undetected, enter part of its adapter name in "Рабочий VPN: имя адаптера" (Work VPN adapter name). Mejgorod disconnects if it detects a routing loop. Core log output is limited to 100 lines per second.

## Building

Use Go 1.25.5 or later on Windows x64. Run these commands in PowerShell from the repository root.

```powershell
.\build.cmd
go test ./...
```

The build produces `dist\Mejgorod.exe`. If the core is missing, the app downloads it on the first connection. To validate imported proxies against a local core without connecting to any servers, set the path and run the integration test.

```powershell
$env:MEJGOROD_TEST_CORE = (Resolve-Path .\dist\data\core\mihomo.exe).Path
go test -run TestMixedMihomo -count=1 .
```

The app uses [fyne.io/systray](https://github.com/fyne-io/systray) for the tray and [yaml.v3](https://github.com/go-yaml/yaml) for YAML. The UI requires [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Its isolated profile lives in %LOCALAPPDATA%\Mejgorod\WebView2. Older data\window folders may contain personal browser data. Do not share the data folder. The UI runs on `127.0.0.1`. The [zashboard](https://github.com/Zephyruso/zashboard) dashboard provides access to the core.
