# ai-consensus-gateway

Un gateway REST chico, escrito en Go. Un LLM redacta una respuesta y otro la revisa, hasta
tres rondas.

También en [inglés](README.md) y, en una versión más corta, en [letón](README.lv.md).

## Cómo funciona

1. `POST /api/v1/consensus` recibe un contexto y un objetivo.
2. El modelo "thinker" escribe una propuesta.
3. El modelo "auditor" contesta `[APPROVED]`, o `[REJECTED]` con sus observaciones.
4. Una propuesta rechazada vuelve al thinker con esas observaciones. Si después de tres
   rondas no hay aprobación, el pedido falla. Una respuesta sin ninguno de los dos prefijos
   cuenta como rechazo.

Los proveedores se eligen por pedido: `gemini` (el predeterminado), `claude` o `gpt`.

## Cómo se corre

```bash
export GEMINI_API_KEY="tu-key"
export ANTHROPIC_API_KEY="tu-key"
export OPENAI_API_KEY="tu-key"
go run .
```

Escucha en el puerto 8080, o en `PORT` si está definida.

## API

- `GET /health`: sonda de liveness y readiness.
- `POST /api/v1/consensus`:

```json
{
  "context": "Tus datos crudos van acá",
  "objective": "Lo que querés lograr",
  "thinker": "claude",
  "auditor": "gemini"
}
```

La respuesta es `{"consensus_result": "..."}`, o `{"error": "..."}` con estado 500.

## Pruebas

`go test ./...` cubre el ciclo de consenso con proveedores guionados: aprobación, rechazo y
reintento, abandono después de tres rondas y errores del proveedor. También prueba la
validación del pedido y el endpoint de salud. Ninguna prueba llama a un proveedor real.

La integración continua corre `gofmt`, `go vet`, `go build` y `go test` en cada push.

## Límites

- No tiene autenticación ni límite de pedidos. No exponerlo así como está.
- El handler HTTP arma sus proveedores desde el entorno, así que el camino completo del
  pedido no está probado de punta a punta.
