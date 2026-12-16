# biTokens

Русскоязычный шлюз (reseller-форк [Bifrost](https://github.com/maximhq/bifrost)) под модель продажи доступа к ключам, закупленным на маркетплейсах.

- Доступ и тарифы для клиентов — в **New API** (`https://newapi.test`).
- **biTokens** — технический / резервный роутер (failover, виртуальные ключи, лимиты) на `https://bifrost.test`, плюс собственный вход в дашборд через **OIDC SSO**.

Репозиторий: `git@github.com:AlmiroN-code/bitokens.git`, форк от `maximhq/bifrost`, база — тег `transports/v2.9.1` (Apache 2.0).

## Что отличается от upstream

| Что | Где | Зачем |
|---|---|---|
| OIDC SSO-вход в дашборд (authorization code + PKCE, state, nonce) | `transports/bifrost-http/handlers/ssologin.go`, `server.go`, `middlewares.go`, `ui/app/_fallbacks/enterprise/components/login/loginView.tsx` | В корпоративной лицензии SSO платное; здесь своё |
| Бренд **biTokens** (title, лоадер, лого, favicon, строки локалей) | `ui/index.html`, `ui/public/bitokens-*`, `ui/lib/hooks/useBranding.ts`, `ui/locales/*/*.json` | Отвязаться от бренда Bifrost |
| Свой брендинг: загрузка логотипа и иконки без enterprise-лицензии (`/api/branding`, раздел Настройки → Брендинг) | `transports/bifrost-http/handlers/branding.go`, `server.go`, `middlewares.go`, `handlers/ui.go`, `ui/app/workspace/config/branding/page.tsx`, `ui/app/_fallbacks/enterprise/components/branding/brandingView.tsx`, `ui/lib/hooks/useBranding.ts`, `ui/components/navigation/navItems.tsx` | Раньше раздел был заглушкой Enterprise |
| Копия Dockerfile для сборки | `transports/Dockerfile.local` | Сборка форка |

Внутренние имена **не менялись** намеренно: env `BIFROST_*`, префиксы `/api/*`, cookie, Go-модуль, имя бинарника, БД. Это оставляет базу совместимой с upstream — обновление делается `git rebase`/cherry-pick поверх тегов `transports/v2.x.y`.

## Сборка

```bash
docker build --build-arg VERSION=2.9.1-bitokens -f transports/Dockerfile.local -t bifrost-fork:sso .
```

Нужен Docker Hub (загрузка `golang:1.27.4-alpine`, `node`, `alpine`) и ~7 минут. UI собирается `npm run build-enterprise` (`vite build && npm run typecheck`).

## Запуск

Обязательные переменные:

```env
APP_HOST=0.0.0.0
APP_PORT=8080
APP_DIR=/app/data
LOG_LEVEL=info
LOG_STYLE=json
BIFROST_SETUP_TOKEN=<секрет первичной настройки>
```

```bash
docker run -d --name bifrost --restart unless-stopped \
  -p 127.0.0.1:8081:8080 \
  -e APP_HOST=0.0.0.0 -e APP_PORT=8080 -e APP_DIR=/app/data \
  -e BIFROST_SETUP_TOKEN=<секрет> \
  -v bifrost_data:/data \
  bifrost-fork:sso
```

Первый вход в панель — с `BIFROST_SETUP_TOKEN` (`docker logs bifrost | grep -i setup` покажет ссылку), далее задаётся логин/пароль администратора.

## OIDC SSO вход в дашборд

SSO работает для входа в **админскую панель biTokens**. Он не влияет на прокси-AI-эндпоинты и на New API.

### Эндпоинты

| Метод | Путь | Авторизация | Описание |
|---|---|---|---|
| `GET` | `/api/sso/config` | публичный | `{"enabled": false}` или `{"enabled": true, "display_name": "..."}` |
| `GET` | `/api/sso/login?next=/...` | публичный | 302 к IdP (`code_challenge` S256, `state`, `nonce`) |
| `GET` | `/api/sso/callback` | публичный | обмен кода на токены, проверка claims, создание сессии, 302 на `next` |
| `PUT` | `/api/sso/admin/config` | admin-сессия (cookie `token`) | сохранить конфиг SSO |

### Шаг 1. Создать OIDC-приложение у провайдера

Подходит любой OIDC-провайдер: Keycloak, Authentik, Authelia, GitLab, Dex, Pocket ID, Google Workspace и т.д.

Нужны:
- **Issuer URL** — корень провайдера, например `https://id.example.com/realms/main` (из него читается `/.well-known/openid-configuration` с `authorization_endpoint`, `token_endpoint`, `userinfo_endpoint`). Для Keycloak это `https://<host>/realms/<realm>`, для Authentik — `https://<host>/application/o/<slug>/`, для Google — `https://accounts.google.com`.
- **Redirect URI (Callback URL)** — `https://bifrost.test/api/sso/callback` (или свой домен, на котором открывается панель).
- **Client ID** и **Client Secret** — конфиденциальный клиент (confidential client).

Scopes: `openid email profile`. Если IdP реально находится за пределами машины с biTokens, redirect URI должен быть доступен из браузера, а token endpoint — с сервера.

### Шаг 2. Сохранить конфиг в biTokens

Сначала получите админ-сессию:

```bash
curl -sk -i https://bifrost.test/api/session/login \
  -H 'content-type: application/json' \
  -d '{"username":"<логин>","password":"<пароль>"}' | grep -i '^set-cookie'
# → token=<...>; Path=/; HttpOnly; SameSite=Lax
```

Затем залейте конфиг (все поля):

```bash
curl -sk -X PUT https://bifrost.test/api/sso/admin/config \
  -H 'content-type: application/json' \
  -H 'Authorization: Bearer <session-token>' \
  -d '{
    "enabled": true,
    "display_name": "Keycloak",
    "issuer_url": "https://id.example.com/realms/main",
    "client_id": "<client-id>",
    "client_secret": "<client-secret>",
    "scopes": ["openid","email","profile"],
    "allowed_emails": [],
    "allowed_domains": ["example.com"],
    "group_claim": "groups",
    "allowed_groups": [],
    "redirect_url": "https://bifrost.test/api/sso/callback",
    "allow_password_login": true
  }'
```

Поля:

| Поле | Значение |
|---|---|
| `enabled` | включает кнопку SSO на странице входа |
| `display_name` | подпись на кнопке: «Войти через **display_name**» |
| `issuer_url`, `client_id`, `client_secret` | обязательны при `enabled: true` |
| `scopes` | по умолчанию `["openid","email","profile"]` |
| `allowed_emails` | белый список e-mail; пусто — без ограничения |
| `allowed_domains` | белый список доменов e-mail; пусто — без ограничения |
| `group_claim` | claim с группами в токене (по умолчанию `groups`) |
| `allowed_groups` | пускать только членов этих групп; пусто — всем |
| `redirect_url` | если пусто — вычисляется из `Host` + `/api/sso/callback` |
| `allow_password_login` | оставлять вход по логину/паролю рядом с SSO |

Ваш провайдер может выдавать группы через claim `groups` только при отдельном scope/mapper — настройте, иначе `allowed_groups` не сработает.

Проверка, что включилось:

```bash
curl -sk https://bifrost.test/api/sso/config
# {"enabled":true,"display_name":"Keycloak"}
curl -sk -o /dev/null -w '%{redirect_url}\n' 'https://bifrost.test/api/sso/login?next=/'
# → https://id.example.com/.../authorize?response_type=code&client_id=...&redirect_uri=...
```

### Шаг 3. Вход

Откройте `https://bifrost.test/login` — появится кнопка «Войти через Keycloak». Она ведёт на `/api/sso/login?next=/...`; после входа на IdP браузер возвращается на `/api/sso/callback`, biTokens создаёт сессию (24 часа, cookie `token`) и переводит на `next` (по умолчанию `/`).

### Ограничения

- Подпись `id_token` сейчас **не проверяется** (claims читаются из JWT, а токен приходит напрямую от token endpoint по TLS). Для боевого включения в интернет нужен go-oidc/JWKS-verifier.
- `nonce` проверяется мягко (только если IdP вернул его в claims).
- `client_secret` хранится в БД открытым текстом, как и пароль админа.
- Ключ конфига в `governance_config`: `sso_login_config`.

## Разработка

- Локальная копия: `/home/almir/bifrost-fork/bifrost`, ветка `reseller-sso`.
- Форк: `https://github.com/AlmiroN-code/bitokens`.
- Обновление upstream: `git fetch upstream && git rebase transports/v2.x.y` (переменные/пути/ключи не менялись, конфликтов быть почти не должно; в локалях правились только значения, не ключи).

## Лицензия

Apache 2.0 (см. `LICENSE`). Оригинальные права и товарные знаки принадлежат Maxim / Bifrost; `biTokens` — собственное имя форка.
