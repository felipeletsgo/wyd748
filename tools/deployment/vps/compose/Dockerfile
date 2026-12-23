FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl socat tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && chmod 1777 /tmp

WORKDIR /srv/wyd-go/game
COPY game/ ./
RUN chmod -R a+rX,u+w,go-w . \
    && chmod 0755 wyd-server wyd-player-api wyd-log-reader \
    && if [ -f wyd-payment-api ]; then chmod 0755 wyd-payment-api; fi

USER 10048:10048
ENTRYPOINT ["./wyd-server"]
