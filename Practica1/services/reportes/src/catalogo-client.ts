import * as grpc from "@grpc/grpc-js";
import * as protoLoader from "@grpc/proto-loader";

export interface Evento {
  id: string | number;
  nombre: string;
  descripcion?: string;
  fecha: string;
  lugar?: string;
  precio?: number;
  capacidad?: number;
  estado: number | string;
  creadoPor?: string;
}

export interface CatalogoClientOptions {
  address: string;
  protoPath: string;
  deadlineMs: number;
}

export class CatalogoError extends Error {
  constructor(
    message: string,
    readonly code: grpc.status,
    readonly details: string,
  ) {
    super(message);
    this.name = "CatalogoError";
  }
}

export class CatalogoClient {
  private readonly client: any;

  constructor(private readonly options: CatalogoClientOptions) {
    const packageDefinition = protoLoader.loadSync(options.protoPath, {
      keepCase: false,
      longs: String,
      enums: Number,
      defaults: true,
      oneofs: true,
    });
    const loaded = grpc.loadPackageDefinition(packageDefinition) as any;
    const Service = loaded.ticketera.catalogo.v1.CatalogoService;
    this.client = new Service(options.address, grpc.credentials.createInsecure());
  }

  async listarEventos(accessToken: string): Promise<Evento[]> {
    const metadata = new grpc.Metadata();
    metadata.set("authorization", `Bearer ${accessToken}`);
    const deadline = new Date(Date.now() + this.options.deadlineMs);

    return new Promise<Evento[]>((resolve, reject) => {
      this.client.listarEventos(
        { incluirCancelados: true },
        metadata,
        { deadline },
        (error: grpc.ServiceError | null, response: { eventos?: Evento[] }) => {
          if (error) {
            reject(new CatalogoError(error.message, error.code, error.details));
            return;
          }
          resolve(response?.eventos || []);
        },
      );
    });
  }

  close(): void {
    this.client.close();
  }
}
