const client = require("prom-client");

const register = new client.Registry();

// Default Node.js runtime metrics
client.collectDefaultMetrics({
  register,
});

// HTTP request counter
const httpRequestsTotal = new client.Counter({
  name: "http_requests_total",
  help: "Total number of HTTP requests",
  labelNames: ["method", "route", "status"],
  registers: [register],
});

// HTTP request duration histogram
const httpRequestDuration = new client.Histogram({
  name: "http_request_duration_seconds",
  help: "HTTP request duration in seconds",
  labelNames: ["method", "route"],
  buckets: [
    0.005, 0.01, 0.025, 0.05, 0.1,
    0.25, 0.5, 1, 2.5, 5, 10,
  ],
  registers: [register],
});

// Active HTTP requests
const httpRequestsInFlight = new client.Gauge({
  name: "http_requests_in_flight",
  help: "Number of HTTP requests currently being processed",
  registers: [register],
});

// Business metric: created tasks
const tasksCreatedTotal = new client.Counter({
  name: "tasks_created_total",
  help: "Total number of tasks created",
  registers: [register],
});

// Notification communication metric
const notificationRequestsTotal = new client.Counter({
  name: "notification_requests_total",
  help: "Total notification requests by outcome",
  labelNames: ["outcome"],
  registers: [register],
});

notificationRequestsTotal.labels("success").inc(0);
notificationRequestsTotal.labels("failure").inc(0);

// Prometheus middleware
function metricsMiddleware(req, res, next) {
  const excludedPaths = [
    "/metrics",
    "/health",
    "/ready",
  ];

  if (excludedPaths.includes(req.path)) {
    return next();
  }

  const start = process.hrtime.bigint();

  httpRequestsInFlight.inc();

  let recorded = false;

  function recordMetrics(aborted = false) {
    if (recorded) return;

    recorded = true;

    const duration =
      Number(process.hrtime.bigint() - start) / 1e9;

    const route = req.route?.path || "unmatched";

    const status = aborted
      ? "aborted"
      : String(res.statusCode);

    httpRequestsTotal.inc({
      method: req.method,
      route,
      status,
    });

    httpRequestDuration.observe(
      {
        method: req.method,
        route,
      },
      duration
    );

    httpRequestsInFlight.dec();
  }

  res.on("finish", () => recordMetrics());

  res.on("close", () => {
    recordMetrics(!res.writableFinished);
  });

  next();
}

module.exports = {
  register,
  metricsMiddleware,
  tasksCreatedTotal,
  notificationRequestsTotal,
};

