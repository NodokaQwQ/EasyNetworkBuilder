FROM alpine:3.21

WORKDIR /app

# Docker buildx 会在构建时自动填充这些变量
ARG TARGETOS
ARG TARGETARCH

COPY node-${TARGETOS}-${TARGETARCH} /app/node

RUN chmod +x /app/node && touch /.enb-node-container && ln -s node /app/Lite-Plus-agent

# New marker is Lite-agent. Keep the komari-agent marker so upgraded
# containers still skip binary self-update.
RUN touch /.lite-agent-container /.komari-agent-container

ENTRYPOINT ["/app/node"]
# 运行时请指定参数
# Please specify parameters at runtime.
# eg: docker run lite-agent -e example.com -t token --enable-remote-control=false
CMD ["--help"]
