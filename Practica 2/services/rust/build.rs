fn main() {
    println!("cargo:rerun-if-changed=../../proto/evento.proto");

    tonic_build::configure()
        .build_server(true)
        .build_client(true)
        .compile_protos(&["../../proto/evento.proto"], &["../../proto"])
        .expect("no se pudo generar el código gRPC");
}
