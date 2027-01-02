# Compile against the exact engine that built the fixture tiles. Only the
# compiler and system development packages are added to the disposable image.
ARG VALHALLA_IMAGE
FROM ${VALHALLA_IMAGE}
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
    g++ pkgconf libboost-dev libprotobuf-dev libcurl4-openssl-dev libczmq-dev \
    libgeotiff-dev liblz4-dev libluajit-5.1-dev libspatialite-dev
COPY probe.cc /tmp/probe.cc
RUN flags="$(pkg-config --static --cflags --libs libvalhalla)" && \
    g++ -std=c++20 -O1 -DNDEBUG -pthread /tmp/probe.cc -o /tmp/probe $flags -lgeotiff
ENTRYPOINT ["/tmp/probe"]
