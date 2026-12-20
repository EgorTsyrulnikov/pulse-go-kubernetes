FROM scratch
COPY pulse-api /api
USER 65532
ENTRYPOINT ["/api"]