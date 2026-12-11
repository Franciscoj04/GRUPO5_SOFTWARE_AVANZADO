import * as grpc from "@grpc/grpc-js";
import * as protoLoader from "@grpc/proto-loader";
export class CatalogoError extends Error {
    code;
    details;
    constructor(message, code, details) {
        super(message);
        this.code = code;
        this.details = details;
        this.name = "CatalogoError";
    }
}
export class CatalogoClient {
    options;
    client;
    constructor(options) {
        this.options = options;
        const packageDefinition = protoLoader.loadSync(options.protoPath, {
            keepCase: false,
            longs: String,
            enums: Number,
            defaults: true,
            oneofs: true,
        });
        const loaded = grpc.loadPackageDefinition(packageDefinition);
        const Service = loaded.ticketera.catalogo.v1.CatalogoService;
        this.client = new Service(options.address, grpc.credentials.createInsecure());
    }
    async listarEventos(accessToken) {
        const metadata = new grpc.Metadata();
        metadata.set("authorization", `Bearer ${accessToken}`);
        const deadline = new Date(Date.now() + this.options.deadlineMs);
        return new Promise((resolve, reject) => {
            this.client.listarEventos({ incluirCancelados: true }, metadata, { deadline }, (error, response) => {
                if (error) {
                    reject(new CatalogoError(error.message, error.code, error.details));
                    return;
                }
                resolve(response?.eventos || []);
            });
        });
    }
    close() {
        this.client.close();
    }
}
