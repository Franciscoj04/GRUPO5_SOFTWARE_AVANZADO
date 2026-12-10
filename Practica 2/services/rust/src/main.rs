use std::{collections::HashMap, env, net::SocketAddr, sync::Arc};

use anyhow::{Context, Result};
use chrono::DateTime;
use serde::Deserialize;
use tonic::{transport::Server, Request, Response, Status};
use tonic_health::{server::health_reporter, ServingStatus};

pub mod eventos {
    pub mod v1 {
        tonic::include_proto!("eventos.v1");
    }
}

use eventos::v1::{
    evento_service_server::{EventoService, EventoServiceServer},
    Evento, ListarEventosRequest, ListarEventosResponse, ObtenerEventoRequest,
};

const EXPECTED_EVENT_COUNT: usize = 1_000;
const LIST_SIZE: usize = 50;

#[derive(Debug, Deserialize)]
struct EventRecord {
    id: String,
    nombre: String,
    artista: String,
    lugar: String,
    ciudad: String,
    fecha: String,
    categoria: String,
    precio: f64,
    capacidad: i32,
    disponible: bool,
}

#[derive(Clone)]
struct EventStore {
    by_id: Arc<HashMap<String, Evento>>,
    ordered: Arc<Vec<Evento>>,
}

impl EventStore {
    fn load(path: &str) -> Result<Self> {
        let contents =
            std::fs::read_to_string(path).with_context(|| format!("no se pudo leer {path:?}"))?;
        let records: Vec<EventRecord> = serde_json::from_str(&contents)
            .with_context(|| format!("no se pudo decodificar {path:?}"))?;

        anyhow::ensure!(
            records.len() == EXPECTED_EVENT_COUNT,
            "se esperaban {} eventos y se recibieron {}",
            EXPECTED_EVENT_COUNT,
            records.len()
        );

        let mut by_id = HashMap::with_capacity(records.len());
        let mut ordered = Vec::with_capacity(records.len());
        for (index, record) in records.into_iter().enumerate() {
            validate_record(&record).with_context(|| format!("evento en la posición {index}"))?;
            anyhow::ensure!(
                !by_id.contains_key(&record.id),
                "evento {:?} repetido",
                record.id
            );

            let event = Evento {
                id: record.id.clone(),
                nombre: record.nombre,
                artista: record.artista,
                lugar: record.lugar,
                ciudad: record.ciudad,
                fecha: record.fecha,
                categoria: record.categoria,
                precio: record.precio,
                capacidad: record.capacidad,
                disponible: record.disponible,
            };
            by_id.insert(record.id, event.clone());
            ordered.push(event);
        }

        Ok(Self {
            by_id: Arc::new(by_id),
            ordered: Arc::new(ordered),
        })
    }

    fn len(&self) -> usize {
        self.ordered.len()
    }
}

fn validate_record(record: &EventRecord) -> Result<()> {
    anyhow::ensure!(
        !record.id.is_empty()
            && !record.nombre.is_empty()
            && !record.artista.is_empty()
            && !record.lugar.is_empty()
            && !record.ciudad.is_empty()
            && !record.categoria.is_empty(),
        "los campos de identidad y descripción son obligatorios"
    );
    DateTime::parse_from_rfc3339(&record.fecha)
        .with_context(|| format!("fecha {:?} no está en RFC3339", record.fecha))?;
    anyhow::ensure!(record.precio >= 0.0, "el precio no puede ser negativo");
    anyhow::ensure!(record.capacidad > 0, "la capacidad debe ser positiva");
    Ok(())
}

#[derive(Clone)]
struct EventoServiceImpl {
    store: EventStore,
}

#[tonic::async_trait]
impl EventoService for EventoServiceImpl {
    async fn obtener_evento(
        &self,
        request: Request<ObtenerEventoRequest>,
    ) -> Result<Response<Evento>, Status> {
        let id = request.into_inner().id.trim().to_owned();
        if id.is_empty() {
            return Err(Status::invalid_argument("id es obligatorio"));
        }

        self.store
            .by_id
            .get(&id)
            .cloned()
            .map(Response::new)
            .ok_or_else(|| Status::not_found(format!("evento {id:?} no encontrado")))
    }

    async fn listar_eventos(
        &self,
        _request: Request<ListarEventosRequest>,
    ) -> Result<Response<ListarEventosResponse>, Status> {
        if self.store.len() < LIST_SIZE {
            return Err(Status::failed_precondition(format!(
                "el catálogo debe contener al menos {LIST_SIZE} eventos"
            )));
        }

        Ok(Response::new(ListarEventosResponse {
            eventos: self.store.ordered.iter().take(LIST_SIZE).cloned().collect(),
            total: LIST_SIZE as i32,
        }))
    }
}

#[tokio::main]
async fn main() -> Result<()> {
    let port = env::var("PORT")
        .unwrap_or_else(|_| "50052".to_owned())
        .parse::<u16>()
        .context("PORT debe ser un número entre 1 y 65535")?;
    let data_path =
        env::var("EVENTOS_DATA").unwrap_or_else(|_| "/app/data/eventos.json".to_owned());
    let store = EventStore::load(&data_path)?;
    let address: SocketAddr = format!("0.0.0.0:{port}").parse()?;

    let (mut health_reporter, health_service) = health_reporter();
    health_reporter
        .set_service_status("", ServingStatus::Serving)
        .await;
    health_reporter
        .set_serving::<EventoServiceServer<EventoServiceImpl>>()
        .await;

    println!(
        "servicio de eventos escuchando en {address} con {} eventos",
        store.len()
    );

    Server::builder()
        .add_service(health_service)
        .add_service(EventoServiceServer::new(EventoServiceImpl { store }))
        .serve(address)
        .await
        .context("servidor gRPC detenido")?;

    Ok(())
}
