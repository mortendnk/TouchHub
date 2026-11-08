# TouchHub API v1

The authoritative description is the OpenAPI 3.1 document
[`server/internal/api/openapi.yaml`](../server/internal/api/openapi.yaml). A running server serves it at
`http://<server>:8000/api/v1/openapi.yaml`; load it into any OpenAPI viewer (Swagger UI, Redoc).

## Authentication

On the home network (the server's own subnets, see D43) the web UI and the API can be used without login for listening and operating; configuration answers 403 until the admin logs in. Requests through a reverse proxy always need a login.
Send one of:
- `X-API-Key: <key>`
- `Authorization: Bearer <key>`
- the `th_session` cookie of the web UI

The admin key is created on first start (`touchhub-cli apikey` on the server shows it). Create a key per client
under *Verwalten > API-Schlüssel*, with `POST /api/v1/apikeys` or `touchhub-cli system key-create <name>`.

## Live events
`GET /api/v1/events` upgrades to a WebSocket. The server first sends one `device.state` event per device, then:

| Type | Data |
|---|---|
| `device.state` | full device state (same as `GET /devices/{id}`) |
| `device.online`, `device.offline`, `device.added` | none, `device_id` is set |
| `stream.title` | `{station_id, title}` |
| `groups.changed`, `stations.changed`, `scenes.changed` | none, refetch the list |
| `migration.finished` | `{status, run_id}` |

## Resources at a glance
| Area | Endpoints | CLI |
|---|---|---|
| Devices | `GET/POST /devices`, `POST /devices/discover`, `GET/DELETE /devices/{id}`, `POST /devices/{id}/refresh` | `devices`, `devices add/discover/remove` |
| Control | `POST /devices/{id}/{volume,bass,key,power,source,name,play}` | `volume`, `bass`, `key`, `power`, `source`, `rename`, `play` |
| Presets | `GET /devices/{id}/presets`, `PUT/DELETE /devices/{id}/presets/{slot}`, `POST .../{slot}/play` | `preset list/set/clear/play` |
| Radio | `GET /radio/search`, `GET/POST /stations`, `GET/PATCH/DELETE /stations/{id}`, `GET /stations/{id}/art` | `radio search`, `station ...` |
| Soundbar | `POST /devices/{id}/{audio,tone,levels,cec,hdmi}` | `soundbar`, `audio`, `tone`, `levels`, `cec`, `hdmi` |
| Speaker settings | `GET/PATCH /devices/{id}/settings` (clock display, auto-off, AUX name, Wi-Fi and versions) | `settings` |
| Bluetooth | `POST /devices/{id}/bluetooth` (`pair`, `select`, `clear`) | `bluetooth` |
| History | `GET /devices/{id}/recents`, `POST /devices/{id}/recents/play` | `recents`, `recents play` |
| Announcements | `POST /devices/{id}/notify` (gong or http URL; also a webhook for doorbells) | `notify` |
| Everywhere, copy | `POST /devices/{id}/party`, `POST /devices/{id}/presets/copy` | `party`, `preset copy` |
| Quiet hours | `GET/PUT /system/quiet-hours` | `quiet-hours` |
| Music library | `GET /library/sources`, `GET /library/browse`, `POST /library/upload`, `POST /library/folder`, `DELETE /library/item`, `POST /devices/{id}/library/play` | `library sources/ls/upload/play` |
| Queue | `GET/POST /devices/{id}/queue` (next, prev, stop) | `queue` |
| Announcement on many | `POST /announce` | `announce` |
| Stereo pair (ST10) | `GET/POST/DELETE /devices/{id}/stereo` | `stereo` |
| Wi-Fi, reset | `POST /devices/{id}/wifi`, `POST /devices/{id}/factory-reset` | `wifi`, `factory-reset` |
| Firmware | `GET /firmware`, `POST /firmware/approve`, `DELETE /firmware/{id}` | `firmware approve/revoke` (on the server) |
| Move playback | `POST /devices/{id}/handoff` | `handoff` |
| Webhooks (outgoing) | `GET/PUT /system/webhooks`, `POST /system/webhooks/test` | |
| Access without login | `GET/PUT /system/access` | |
| Scenes | `GET/POST /scenes`, `POST /scenes/tv-mode`, `PUT/DELETE /scenes/{id}`, `POST /scenes/{id}/run` (webhook) | `scene list/run/tv-mode/delete` |
| Groups | `GET/POST /groups`, `PUT/DELETE /groups/{id}`, `POST /groups/{id}/{apply,dissolve,volume}` | `group ...` |
| Migration | `POST /migration/{scan,start,verify,revert,presets}`, `GET /migration/runs/{id}`, `GET /backups` | `migrate ...`, `backup list` |
| System | `GET /system/health`, `GET /system/logs`, `POST /system/apikey/rotate`, `GET/POST/DELETE /apikeys` | `system ...` |

On the server itself the CLI finds the local daemon and its admin key on its own (run it as the `touchhub` user).
From another machine pass `--api http://<server>:8000 --api-key <key>`.

## Example
```bash
KEY=th_...
curl -H "X-API-Key: $KEY" http://192.168.178.109:8000/api/v1/devices
curl -H "X-API-Key: $KEY" -X POST -d '{"level":25}' http://192.168.178.109:8000/api/v1/devices/F45EAB000020/volume
```
