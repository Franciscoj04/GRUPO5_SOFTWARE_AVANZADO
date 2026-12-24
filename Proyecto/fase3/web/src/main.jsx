import { Html5Qrcode } from 'html5-qrcode'
import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { auth, rpc } from './api'
import './styles.css'

const money = (cents, currency) => `${currency} ${(cents / 100).toFixed(2)}`
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

function useTask() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run = async (fn) => {
    setBusy(true)
    setError('')
    try { await fn() } catch (e) { setError(e.message) } finally { setBusy(false) }
  }
  return { busy, error, run }
}

function Buy() {
  const [events, setEvents] = useState([])
  const [event, setEvent] = useState()
  const [seats, setSeats] = useState([])
  const [zone, setZone] = useState('')
  const [seat, setSeat] = useState()
  const [order, setOrder] = useState()
  const { busy, error, run } = useTask()
  const saved = `orden:${auth.subject}`

  const follow = async (ordenId) => {
    for (let i = 0; i < 30; i++) {
      const { orden } = await rpc('ConsultarOrden', { ordenId })
      setOrder(orden)
      if (orden.estado === 'CANCELADA' || orden.codigoQr) return
      await wait(1000)
    }
    throw new Error('El boleto sigue en proceso. Use Actualizar.')
  }

  useEffect(() => { run(async () => setEvents((await rpc('ListarEventos')).eventos)) }, [])

  const open = (e) => run(async () => {
    const r = await rpc('ObtenerDisponibilidad', { eventoId: e.eventoId, soloLibres: true })
    setEvent(e); setSeats(r.asientos); setZone(e.zonas[0]?.zonaId); setSeat()
  })

  const pay = () => run(async () => {
    const reserva = await rpc('ReservarAsiento', { eventoId: event.eventoId, asientoId: seat.asientoId, idempotencyKey: crypto.randomUUID() })
    const { orden } = await rpc('CrearOrden', { reservaId: reserva.reservaId, metodoPago: 'TARJETA_OK', idempotencyKey: reserva.reservaId })
    localStorage.setItem(saved, orden.ordenId)
    setOrder(orden); setEvent()
    await follow(orden.ordenId)
  })

  const last = localStorage.getItem(saved)
  const price = event?.zonas.find((z) => z.zonaId === zone)

  return (
    <>
      {error && <p className="bad">{error}</p>}
      {busy && <p>Cargando...</p>}
      {order ? (
        <section>
          <h2>{order.estado}</h2>
          {order.codigoQr && <img src={order.codigoQr} alt="Codigo QR del boleto" />}
          {order.motivoCancelacion && <p className="bad">{order.motivoCancelacion}</p>}
          <button disabled={busy} onClick={() => run(() => follow(order.ordenId))}>Actualizar</button>
          <button onClick={() => setOrder()}>Volver a eventos</button>
        </section>
      ) : event ? (
        <section>
          <h2>{event.nombre}</h2>
          <select value={zone} onChange={(e) => { setZone(e.target.value); setSeat() }}>
            {event.zonas.map((z) => <option key={z.zonaId} value={z.zonaId}>{z.nombre}</option>)}
          </select>
          <div className="seats">
            {seats.filter((s) => s.zonaId === zone).map((s) => (
              <button key={s.asientoId} aria-pressed={s === seat} onClick={() => setSeat(s)}>{s.fila}{s.numero}</button>
            ))}
          </div>
          <div className="bar">
            <button disabled={!seat || busy} onClick={pay}>Pagar {price && money(price.precioCentavos, event.moneda)}</button>
            <button onClick={() => setEvent()}>Volver</button>
          </div>
        </section>
      ) : (
        <section>
          {last && <button onClick={() => run(() => follow(last))}>Ver mi ultimo boleto</button>}
          {events.map((e) => (
            <button key={e.eventoId} disabled={busy} onClick={() => open(e)}>{e.nombre} - {e.lugar}</button>
          ))}
        </section>
      )}
    </>
  )
}

function Gate() {
  const [result, setResult] = useState()
  const [scanning, setScanning] = useState(false)
  const [cameraError, setCameraError] = useState('')
  const camera = useRef()

  const validate = async (text) => {
    try {
      const r = await rpc('ValidarBoleto', { contenidoQr: text })
      setResult({ ok: true, text: `ADMITIDO. Orden ${r.ordenId}` })
    } catch (e) {
      setResult({ ok: false, text: `RECHAZADO: ${e.message}` })
    }
  }

  useEffect(() => {
    if (!scanning) return
    const reader = new Html5Qrcode('reader')
    let done = false
    const started = reader.start({ facingMode: 'environment' }, { fps: 10, qrbox: 220 }, (text) => {
      if (done) return
      done = true
      setScanning(false)
      validate(text)
    }).catch(() => { setCameraError('No se pudo abrir la camara. Use la imagen.'); setScanning(false) })
    return () => { started.then(() => reader.isScanning && reader.stop()) }
  }, [scanning])

  const fromFile = async (file) => {
    if (!file) return
    try { await validate(await new Html5Qrcode('file-reader').scanFile(file, false)) }
    catch { setResult({ ok: false, text: 'No se encontro un QR en la imagen' }) }
  }

  return (
    <section>
      {result && <p className={result.ok ? 'good' : 'bad'}>{result.text}</p>}
      <button onClick={() => { setResult(); setCameraError(''); setScanning(!scanning) }}>{scanning ? 'Detener' : 'Escanear con camara'}</button>
      {cameraError && <p className="bad">{cameraError}</p>}
      {scanning && <div id="reader" ref={camera} />}
      <label>Validar desde una imagen
        <input type="file" accept="image/*" onChange={(e) => { fromFile(e.target.files[0]); e.target.value = '' }} />
      </label>
      <div id="file-reader" hidden />
    </section>
  )
}

function App() {
  const roles = auth.realmAccess?.roles ?? []
  const staff = roles.includes('organizador-staff')
  return (
    <main>
      <header>
        <strong>{auth.tokenParsed?.preferred_username}</strong>
        <button onClick={() => auth.logout({ redirectUri: `${location.origin}/` })}>Salir</button>
      </header>
      {staff ? <Gate /> : <Buy />}
    </main>
  )
}

const view = createRoot(document.getElementById('root'))
auth.init({ onLoad: 'login-required', pkceMethod: 'S256', checkLoginIframe: false })
  .then(() => view.render(<App />))
  .catch(() => view.render(<p>No se pudo iniciar sesion. Verifique Keycloak y recargue.</p>))
