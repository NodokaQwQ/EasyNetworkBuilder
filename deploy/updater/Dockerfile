FROM alpine:3.23
RUN apk add --no-cache python3 ca-certificates docker-cli docker-cli-compose
COPY enb-updater.py /usr/local/lib/enb-updater/enb-updater.py
ENTRYPOINT ["python3", "/usr/local/lib/enb-updater/enb-updater.py"]
CMD ["--container"]
