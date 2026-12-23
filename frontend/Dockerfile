# web (M8): Node builds the static site, unprivileged nginx serves it. More: README.md#container.
FROM node:24-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM nginxinc/nginx-unprivileged:stable-alpine
ARG VERSION=dev
LABEL org.opencontainers.image.version=$VERSION
COPY nginx/default.conf /etc/nginx/conf.d/default.conf
COPY nginx/security-headers.conf /etc/nginx/mycloud/security-headers.conf
COPY --from=build /app/nginx/csp.conf /etc/nginx/mycloud/csp.conf
COPY --from=build /app/out /usr/share/nginx/html
RUN printf '%s\n' "$VERSION" > /usr/share/nginx/html/version.txt
EXPOSE 8080
ENTRYPOINT ["nginx", "-g", "daemon off;"]
