import Keycloak from 'keycloak-js'
import protobuf from 'protobufjs'
import proto from '../../monolito/proto/ticketera.proto?raw'

// En produccion todo se sirve desde el mismo dominio; en desarrollo son puertos distintos.
const dev = import.meta.env.DEV
const API = dev ? 'http://localhost:8000' : ''
const root = protobuf.parse(proto).root

export const auth = new Keycloak({
  url: dev ? 'http://localhost:8080' : `${location.origin}/auth`,
  realm: 'ticketera',
  clientId: 'ticketera-web',
})

const hex = (n) => Array.from(crypto.getRandomValues(new Uint8Array(n)), (b) => b.toString(16).padStart(2, '0')).join('')

export async function rpc(method, data = {}) {
  try {
    await auth.updateToken(30)
  } catch {
    await auth.login()
  }
  const Req = root.lookupType(`ticketera.${method}Request`)
  const Res = root.lookupType(`ticketera.${method}Response`)
  const msg = Req.encode(Req.fromObject(data)).finish()
  const frame = new Uint8Array(5 + msg.length)
  new DataView(frame.buffer).setUint32(1, msg.length)
  frame.set(msg, 5)

  const res = await fetch(`${API}/ticketera.TicketeraService/${method}`, {
    method: 'POST',
    body: frame,
    signal: AbortSignal.timeout(15000),
    headers: {
      'content-type': 'application/grpc-web+proto',
      'x-grpc-web': '1',
      authorization: `Bearer ${auth.token}`,
      correlation_id: crypto.randomUUID(),
      traceparent: `00-${hex(16)}-${hex(8)}-01`,
    },
  })
  const bytes = new Uint8Array(await res.arrayBuffer())
  let status = res.headers.get('grpc-status')
  let message = res.headers.get('grpc-message')
  let body
  for (let i = 0; i + 5 <= bytes.length; ) {
    const size = new DataView(bytes.buffer, i + 1, 4).getUint32(0)
    const part = bytes.subarray(i + 5, i + 5 + size)
    if (bytes[i] & 0x80) {
      const trailers = new TextDecoder().decode(part)
      status = /grpc-status:\s*(\d+)/.exec(trailers)?.[1] ?? status
      message = /grpc-message:\s*([^\r\n]*)/.exec(trailers)?.[1] ?? message
    } else body = part
    i += 5 + size
  }
  if (status !== '0' || !body) {
    throw new Error(decodeURIComponent(message || `Error de red (HTTP ${res.status}, gRPC ${status})`))
  }
  return Res.toObject(Res.decode(body), { defaults: true, arrays: true, enums: String, longs: Number })
}
