# Compile against the exact engine that built the fixture tiles. Only the
# compiler and system development packages are added to the disposable image.
ARG VALHALLA_IMAGE=scratch
FROM ${VALHALLA_IMAGE}
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
    g++ pkgconf libboost-dev libprotobuf-dev libcurl4-openssl-dev libczmq-dev \
    libgeotiff-dev liblz4-dev libluajit-5.1-dev libspatialite-dev libssl-dev
COPY probe.cc /tmp/probe.cc
# Valhalla is static. Use the runner's shared system libraries for its
# dependencies, without pulling in private dependencies of those libraries.
RUN flags="$(pkg-config --cflags --libs libvalhalla libczmq libcurl spatialite sqlite3 luajit geos openssl libtiff-4 liblz4)" && \
    g++ -std=c++20 -O1 -DNDEBUG -pthread /tmp/probe.cc -o /tmp/probe $flags -lgeotiff
ENTRYPOINT ["/tmp/probe"]
