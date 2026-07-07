# Zoko WhatsApp Dashboard

A small dashboard for Zoko's WhatsApp integration:

- **Backend** (`backend/`, Go) — registers a webhook with Zoko, receives inbound/outbound
  message events, keeps an in-memory tally of today's stats, and exposes an endpoint to
  send a WhatsApp template message.
- **Frontend** (`frontend/`, React + Vite) — shows the stats dashboard (unique members,
  unique agents, first-reply speed) and a form to send a message.

## Prerequisites

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+
- [ngrok](https://ngrok.com/download) (free account is fine) — used to expose your local
  backend to the internet so Zoko can deliver webhook events to it
- A Zoko account with an API key (Zoko dashboard → Settings → API)

## 1. Configure the backend

```
cd backend
cp .env.example .env
```

Edit `backend/.env`:

```
ZOKO_API_KEY=your-zoko-api-key
WEBHOOK_URL=https://your-ngrok-subdomain.ngrok-free.app/webhook
```

- `ZOKO_API_KEY` is required.
- `WEBHOOK_URL` is only a fallback — if ngrok is running locally, the backend detects the
  live tunnel URL automatically (see step 2) and ignores this value. Set it if you're
  running behind a fixed/paid ngrok domain or a different tunnel provider.

## 2. Start ngrok

In a separate terminal, expose port 8080 (the backend's port):

```
ngrok http 8080
```

Keep this running. Note the `https://xxxx.ngrok-free.app` URL it prints — on the free
plan this URL changes every time you restart ngrok.

## 3. Run the backend

```
cd backend
go run main.go
```

On startup the backend:

1. Asks the local ngrok agent (`http://localhost:4040/api/tunnels`) for the current
   public HTTPS URL. If ngrok isn't running, it falls back to `WEBHOOK_URL` from `.env`.
2. Registers that URL with Zoko as the webhook endpoint via
   `POST https://chat.zoko.io/v2/webhook`, subscribing to the `message:user:in` and
   `message:store:out` events.
3. Starts listening on `http://localhost:8080` with routes:
   - `POST /send` — sends a WhatsApp template message to a recipient
   - `GET /stats` — returns today's aggregated stats
   - `POST /webhook` — receives events from Zoko

You should see `webhook registered: https://.../webhook` in the logs. If you see a
warning instead, register the webhook manually (see below).

## 4. Run the frontend

```
cd frontend
npm install
npm run dev
```

Open the printed local URL (Vite default: `http://localhost:5173`, though the backend's
CORS is set to allow `http://localhost:3000` — if your dev server picks a different port,
update the `Access-Control-Allow-Origin` value in `backend/main.go`'s `corsMiddleware`,
or run Vite on port 3000).

The frontend talks to the backend at `http://localhost:8080` (hardcoded as `BACKEND` in
`frontend/src/App.tsx`).

## Updating the webhook manually in the Zoko web app

The backend re-registers the webhook automatically every time it starts, so for local
dev you usually don't need to touch anything in Zoko's UI — just restart the backend
after ngrok gives you a new URL. Use the manual steps below only if automatic
registration fails, or you're pointing Zoko at a permanent/production URL:

1. Log in to the [Zoko web app](https://app.zoko.io).
2. Go to **Settings → Integrations → Webhooks** (Zoko may also call this **API/Webhook
   settings** depending on your plan).
3. Set the webhook URL to your public endpoint, e.g. `https://xxxx.ngrok-free.app/webhook`
   (must end in `/webhook`, and must be HTTPS).
4. Make sure these events are enabled, since the backend only handles these:
   - `message:user:in`
   - `message:store:out`
5. Save. Zoko will start POSTing events to that URL.

You can verify what's currently registered, or push an update yourself, by calling the
same API the backend uses:

```
curl -X POST https://chat.zoko.io/v2/webhook \
  -H "Content-Type: application/json" \
  -H "apikey: $ZOKO_API_KEY" \
  -d '{"url":"https://xxxx.ngrok-free.app/webhook","events":["message:user:in","message:store:out"]}'
```

## Notes

- Stats reset conceptually every day — `GET /stats` only counts events from local
  midnight onward (events themselves stay in memory for the process lifetime).
- All state is in-memory; restarting the backend clears accumulated events (webhook
  re-registration still happens, so new events keep flowing in).
- `backend/.env` is gitignored — never commit real API keys. Use `backend/.env.example`
  as the template.
