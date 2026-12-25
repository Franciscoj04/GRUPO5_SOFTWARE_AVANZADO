import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { auth, rpc } from './api'
import './styles.css'

const money = (cents, currency) => `${currency} ${(cents / 100).toFixed(2)}`
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

function useTask() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const run = async (task) => {
    setBusy(true)
    setError('')
    try {
      return await task()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'No se pudo completar la solicitud.')
      return undefined
    } finally {
      setBusy(false)
    }
  }
  return { busy, error, run }
}

function Notice({ children, kind = 'info' }) {
  return <p className={`notice ${kind}`} role={kind === 'error' ? 'alert' : 'status'}>{children}</p>
}

function OrderCard({ order, busy, onRefresh, onBack }) {
  const completed = Boolean(order.codigoQr)
  const cancelled = order.estado === 'CANCELADA'
  return (
    <section className="panel order-panel" aria-labelledby="order-title">
      <div className="eyebrow">Tu compra</div>
      <h2 id="order-title">{completed ? 'Boleto listo' : cancelled ? 'Compra cancelada' : order.estado}</h2>
      {completed ? (
        <>
          <p>Presenta este código QR en la entrada. También puedes guardar la imagen para abrirla sin conexión.</p>
          <img className="ticket-qr" src={order.codigoQr} alt={`Código QR del boleto de la orden ${order.ordenId}`} />
          <a className="button button-secondary" href={order.codigoQr} download={`boleto-${order.ordenId}.png`}>Guardar boleto</a>
        </>
      ) : cancelled ? (
        <Notice kind="error">{order.motivoCancelacion || 'La orden no pudo completarse.'}</Notice>
      ) : (
        <>
          <p>El pago está en proceso. Puedes consultar el estado otra vez en unos segundos.</p>
          {order.motivoCancelacion && <Notice kind="error">{order.motivoCancelacion}</Notice>}
          <button disabled={busy} onClick={onRefresh}>Actualizar estado</button>
        </>
      )}
      <button className="button-secondary" onClick={onBack}>Volver a eventos</button>
    </section>
  )
}

function Buy() {
  const [events, setEvents] = useState([])
  const [event, setEvent] = useState()
  const [seats, setSeats] = useState([])
  const [zone, setZone] = useState('')
  const [seatId, setSeatId] = useState('')
  const [reservationKey, setReservationKey] = useState('')
  const [order, setOrder] = useState()
  const { busy, error, run } = useTask()
  const saved = `orden:${auth.subject}`

  const follow = async (orderId) => {
    for (let attempt = 0; attempt < 30; attempt++) {
      const response = await rpc('ConsultarOrden', { ordenId: orderId })
      setOrder(response.orden)
      if (response.orden.estado === 'CANCELADA' || response.orden.codigoQr) return response.orden
      await wait(1000)
    }
    throw new Error('El boleto sigue en proceso. Usa “Actualizar estado” para consultar de nuevo.')
  }

  useEffect(() => {
    let active = true
    run(async () => {
      const response = await rpc('ListarEventos')
      if (active) setEvents(response.eventos ?? [])
    })
    return () => { active = false }
  }, [])

  const openEvent = (selectedEvent) => run(async () => {
    const response = await rpc('ObtenerDisponibilidad', { eventoId: selectedEvent.eventoId, soloLibres: true })
    setEvent(selectedEvent)
    setSeats(response.asientos ?? [])
    setZone(selectedEvent.zonas?.[0]?.zonaId ?? '')
    setSeatId('')
    setReservationKey('')
  })

  const pay = () => run(async () => {
    if (!event || !seatId) throw new Error('Selecciona un asiento disponible.')
    const reservation = await rpc('ReservarAsiento', {
      eventoId: event.eventoId,
      asientoId: seatId,
      idempotencyKey: reservationKey,
    })
    const response = await rpc('CrearOrden', {
      reservaId: reservation.reservaId,
      metodoPago: 'TARJETA_OK',
      idempotencyKey: reservation.reservaId,
    })
    localStorage.setItem(saved, response.orden.ordenId)
    setOrder(response.orden)
    setEvent(undefined)
    await follow(response.orden.ordenId)
  })

  const lastOrderId = localStorage.getItem(saved)
  const selectedSeat = seats.find((candidate) => candidate.asientoId === seatId)
  const selectedZone = event?.zonas?.find((candidate) => candidate.zonaId === zone)
  const visibleSeats = seats.filter((candidate) => candidate.zonaId === zone)

  return (
    <>
      {error && <Notice kind="error">{error}</Notice>}
      {busy && <Notice>Procesando solicitud…</Notice>}
      {order ? (
        <OrderCard
          order={order}
          busy={busy}
          onRefresh={() => run(() => follow(order.ordenId))}
          onBack={() => setOrder(undefined)}
        />
      ) : event ? (
        <section className="panel" aria-labelledby="event-title">
          <button className="text-button" onClick={() => setEvent(undefined)}>← Todos los eventos</button>
          <div className="eyebrow">Selecciona tu lugar</div>
          <h2 id="event-title">{event.nombre}</h2>
          <p className="muted">{event.lugar}</p>
          <label htmlFor="zone">Zona</label>
          <select id="zone" value={zone} onChange={(e) => { setZone(e.target.value); setSeatId(''); setReservationKey('') }}>
            {(event.zonas ?? []).map((candidate) => (
              <option key={candidate.zonaId} value={candidate.zonaId}>{candidate.nombre}</option>
            ))}
          </select>
          {visibleSeats.length ? (
            <div className="seats" aria-label="Asientos disponibles">
              {visibleSeats.map((candidate) => (
                <button
                  className="seat"
                  key={candidate.asientoId}
                  aria-pressed={candidate.asientoId === seatId}
                  onClick={() => {
                    if (candidate.asientoId === seatId) return
                    setSeatId(candidate.asientoId)
                    setReservationKey(crypto.randomUUID())
                  }}
                  title={`Fila ${candidate.fila}, asiento ${candidate.numero}`}
                >{candidate.fila}{candidate.numero}</button>
              ))}
            </div>
          ) : <Notice>No quedan asientos disponibles en esta zona.</Notice>}
          <div className="checkout">
            <div>
              <span className="muted">{selectedSeat ? `Asiento ${selectedSeat.fila}${selectedSeat.numero}` : 'Elige un asiento'}</span>
              {selectedZone && <strong>{money(selectedZone.precioCentavos, event.moneda)}</strong>}
            </div>
            <button disabled={!selectedSeat || busy} onClick={pay}>Continuar al pago</button>
          </div>
          <small className="muted">Pago de demostración para la evaluación del flujo de compra.</small>
        </section>
      ) : (
        <section className="panel" aria-labelledby="events-title">
          <div className="eyebrow">Cartelera</div>
          <h2 id="events-title">Próximos eventos</h2>
          {lastOrderId && <button className="button-secondary" disabled={busy} onClick={() => run(() => follow(lastOrderId))}>Ver mi último boleto</button>}
          {events.length ? (
            <div className="event-list">
              {events.map((candidate) => (
                <article className="event-card" key={candidate.eventoId}>
                  <div className="event-mark" aria-hidden="true">♫</div>
                  <div className="event-details">
                    <h3>{candidate.nombre}</h3>
                    <p>{candidate.lugar}</p>
                    {candidate.fecha && <time dateTime={candidate.fecha}>{new Date(candidate.fecha).toLocaleString()}</time>}
                  </div>
                  <button disabled={busy} onClick={() => openEvent(candidate)}>Ver asientos</button>
                </article>
              ))}
            </div>
          ) : !busy && <Notice>No hay eventos disponibles por el momento.</Notice>}
        </section>
      )}
    </>
  )
}

function Gate() {
  const [result, setResult] = useState()
  const [scanning, setScanning] = useState(false)
  const [cameraError, setCameraError] = useState('')
  const [busy, setBusy] = useState(false)

  const validate = async (text) => {
    setBusy(true)
    setResult(undefined)
    try {
      const response = await rpc('ValidarBoleto', { contenidoQr: text })
      setResult({ ok: true, text: `ADMITIDO · Orden ${response.ordenId} · Asiento ${response.asientoId}` })
    } catch (e) {
      setResult({ ok: false, text: `RECHAZADO · ${e.message}` })
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    if (!scanning) return undefined
    let active = true
    let reader
    const fail = () => {
      if (active) {
        setCameraError('No se pudo abrir la cámara. Puedes validar una imagen del código QR.')
        setScanning(false)
      }
    }
    const started = import('html5-qrcode').then(({ Html5Qrcode }) => {
      if (!active) return undefined
      reader = new Html5Qrcode('reader')
      return reader.start(
        { facingMode: 'environment' },
        { fps: 10, qrbox: { width: 240, height: 240 } },
        (text) => {
          if (!active) return
          active = false
          setScanning(false)
          void validate(text)
        },
      )
    }).catch(fail)
    return () => {
      active = false
      started.then(() => reader?.isScanning && reader.stop()).catch(() => {})
    }
  }, [scanning])

  const fromFile = async (file) => {
    if (!file) return
    setBusy(true)
    setResult(undefined)
    try {
      const { Html5Qrcode } = await import('html5-qrcode')
      const reader = new Html5Qrcode('file-reader')
      await validate(await reader.scanFile(file, false))
    } catch {
      setResult({ ok: false, text: 'No se encontró un código QR legible en la imagen.' })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel" aria-labelledby="gate-title">
      <div className="eyebrow">Personal del evento</div>
      <h2 id="gate-title">Validar boleto</h2>
      <p>Escanea el código QR del boleto. El sistema rechazará un segundo uso.</p>
      {result && <Notice kind={result.ok ? 'success' : 'error'}>{result.text}</Notice>}
      {cameraError && <Notice kind="error">{cameraError}</Notice>}
      {busy && <Notice>Validando boleto…</Notice>}
      <button disabled={busy} onClick={() => { setResult(undefined); setCameraError(''); setScanning((value) => !value) }}>
        {scanning ? 'Detener cámara' : 'Escanear con cámara'}
      </button>
      {scanning && <div id="reader" className="camera-view" />}
      <label className="upload-label" htmlFor="qr-image">O selecciona una imagen del código</label>
      <input id="qr-image" type="file" accept="image/*" disabled={busy} onChange={(e) => { void fromFile(e.target.files?.[0]); e.target.value = '' }} />
      <div id="file-reader" hidden />
    </section>
  )
}

function App() {
  const roles = auth.realmAccess?.roles ?? []
  const buyer = roles.includes('comprador')
  const staff = roles.includes('organizador-staff') || roles.includes('administrador')
  return (
    <main>
      <header className="app-header">
        <a className="brand" href="/" aria-label="Ticketera, inicio"><span className="brand-icon">T</span><span>Ticketera</span></a>
        <div className="account">
          <span>{auth.tokenParsed?.preferred_username}</span>
          <button className="text-button" onClick={() => auth.logout({ redirectUri: `${location.origin}/` })}>Salir</button>
        </div>
      </header>
      <div className="hero">
        <p className="eyebrow">Entradas en un solo lugar</p>
        <h1>Vive la música.<br /><span>Guarda tu lugar.</span></h1>
      </div>
      {staff ? <Gate /> : buyer ? <Buy /> : <section className="panel"><h2>Tu cuenta no tiene acceso a esta pantalla</h2><p>Inicia sesión con un usuario comprador o de personal del evento.</p></section>}
      <footer>Ticketera · Acceso seguro con Keycloak</footer>
    </main>
  )
}

const view = createRoot(document.getElementById('root'))
auth.init({ onLoad: 'login-required', pkceMethod: 'S256', checkLoginIframe: false })
  .then(() => view.render(<App />))
  .catch(() => view.render(<main><Notice kind="error">No se pudo iniciar sesión. Verifica que Keycloak esté disponible y recarga la página.</Notice></main>))
