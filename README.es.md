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

| Variable | Valor por defecto | Qué define |
|---|---|---|
| `PORT` | `8080` | El puerto donde escucha |
| `GEMINI_API_KEY` | | La clave de `gemini` |
| `GEMINI_MODEL` | `gemini-4-hydrogen` | El modelo de Gemini |
| `ANTHROPIC_API_KEY` | | La clave de `claude` |
| `ANTHROPIC_MODEL` | `claude-opus-5-5` | El modelo de Claude |
| `OPENAI_API_KEY` | | La clave de `gpt` |
| `OPENAI_MODEL` | `gpt-6-luna` | El modelo de OpenAI |

Los modelos por defecto eran los vigentes en diciembre de 2026. Los proveedores retiran
modelos, así que conviene mirar su página de modelos antes de confiar en un valor por
defecto.

A Claude se lo llama con el SDK oficial de Go; a Gemini y a OpenAI, por REST. Cuando Claude
rechaza un pedido por política, la API puede atenderlo con otro modelo dentro de la misma
llamada (respaldo del lado del servidor). Un rechazo que igual vuelve es un error.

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

| Estado | Qué significa | Cuerpo |
|---|---|---|
| 200 | El auditor aprobó una respuesta | `{"consensus_result": "..."}` |
| 400 | JSON inválido, falta un campo o el proveedor no existe | `{"error": "..."}` |
| 413 | El cuerpo pesa más de 1 MiB | `{"error": "..."}` |
| 422 | No hubo aprobación después de tres rondas | `{"error": "..."}` |
| 502 | Falló un proveedor | `{"error": "..."}` |

## Pruebas

`go test ./...` cubre:

- El ciclo de consenso: aprobación, rechazo y reintento, abandono después de tres rondas y
  errores del proveedor.
- La API HTTP, del pedido al código de estado, con proveedores guionados.
- Cada proveedor contra un servidor HTTP local: el pedido que manda, la respuesta que lee y
  los errores que informa.

Ninguna prueba llama a un proveedor real. La integración continua corre `gofmt`, `go vet`,
`go build` y `go test` en cada push.

## Límites

- No tiene autenticación ni límite de pedidos. No exponerlo así como está.
- Los proveedores no se ejercitaron contra las API reales desde la integración continua de
  este repo: las pruebas usan servidores locales.

## Licencia

MIT. Ver [LICENSE](LICENSE).
