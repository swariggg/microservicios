FROM node:24-alpine
WORKDIR /app
COPY package.json .
RUN npm install --omit=dev
COPY index.js .
VOLUME /data
ENV DB_PATH=/data/products.db
EXPOSE 8003
CMD ["node", "index.js"]
