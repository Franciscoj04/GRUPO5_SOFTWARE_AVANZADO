# Bateria de benchmarking. En Windows usar Git Bash (o ejecutar directamente
# `bash scripts/benchmark.sh`). Variables: SVC=go|rust|dotnet|spring
SHELL := bash
.PHONY: build imagenes arranque bench bench-svc smoke resumen clean

build:            ## Construye las 4 imagenes
	docker compose build

imagenes:         ## Tamano de cada imagen -> results/raw/imagenes.csv
	bash scripts/medir-imagen.sh

arranque:         ## Tiempo hasta SERVING -> results/raw/arranque.csv
	bash scripts/medir-arranque.sh 3

bench: build      ## Bateria completa: 4 lenguajes x 2 escenarios x 3 reps
	bash scripts/benchmark.sh

bench-svc:        ## Un solo servicio: make bench-svc SVC=go
	bash scripts/benchmark.sh $(SVC)

smoke:            ## Prueba de humo rapida (NO son mediciones) -> results/smoke/
	QUICK=1 bash scripts/benchmark.sh

resumen:         ## Tablas y graficas desde results/raw (requiere: pip install matplotlib)
	python scripts/resumen.py

clean:            ## Borra resultados crudos y de prueba
	rm -rf results/raw results/smoke
