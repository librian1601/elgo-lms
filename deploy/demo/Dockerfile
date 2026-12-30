# Image of the reset service in docker-compose.demo.yml: the elgo-lms program of
# the demo, with what reset-demo.sh needs around it.
#
# "elgo-lms" is not a public image. Compose passes in the image of the service
# "app" under that name (additional_contexts, Compose 2.34 or newer).
FROM node:22-alpine
RUN apk add --no-cache bash postgresql-client tzdata \
    && install -d -o 10001 -g 10001 -m 0750 /var/lib/elgo-lms
COPY --from=elgo-lms /usr/local/bin/elgo-lms /usr/local/bin/elgo-lms
COPY reset-demo.sh seed-demo.mjs /opt/elgo-demo/
WORKDIR /tmp
USER 10001:10001
ENTRYPOINT ["/opt/elgo-demo/reset-demo.sh"]
CMD ["--loop"]
