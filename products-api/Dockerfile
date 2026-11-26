FROM node:24-alpine
WORKDIR /app
COPY package.json index.js ./
RUN mkdir /data
ENV DB_PATH=/data/products.db
EXPOSE 8003
CMD ["node", "index.js"]
