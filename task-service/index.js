const express = require("express");
const jwt = require("jsonwebtoken");
const axios = require("axios");

const {
  register,
  metricsMiddleware,
  tasksCreatedTotal,
  notificationRequestsTotal,
} = require("./metrics");

const app = express();

// Prometheus middleware
app.use(metricsMiddleware);

app.use(express.json({ limit: "100kb" }));

// Environment variables
const SECRET = process.env.JWT_SECRET;

const NOTIFY_URL =
  process.env.NOTIFY_URL || "http://notify-service:8080";

const PORT = process.env.PORT || 3000;

if (!SECRET) {
  console.error("FATAL ERROR: JWT_SECRET is not defined.");
  process.exit(1);
}

// Temporary in-memory storage
let tasks = [];
let nextId = 1;

// Authentication middleware
function authMiddleware(req, res, next) {
  const header = req.headers["authorization"];

  if (!header || !header.startsWith("Bearer ")) {
    return res.status(401).json({
      error: "Missing or invalid authorization header",
    });
  }

  const token = header.split(" ")[1];

  try {
    const decoded = jwt.verify(token, SECRET, {
      algorithms: ["HS256"],
    });

    req.user = decoded.username;

    next();
  } catch (err) {
    return res.status(403).json({
      error: "Invalid or expired token",
    });
  }
}

// Prometheus metrics endpoint
app.get("/metrics", async (req, res) => {
  try {
    res.set("Content-Type", register.contentType);

    res.end(await register.metrics());
  } catch (error) {
    res.status(500).end("Failed to collect metrics");
  }
});

// Root endpoint
app.get("/", (req, res) => {
  res.json({
    message: "Task Service Running",
    service: "task-service",
  });
});

// Kubernetes liveness probe
app.get("/health", (req, res) => {
  res.status(200).json({
    status: "healthy",
  });
});

// Kubernetes readiness probe
app.get("/ready", (req, res) => {
  res.status(200).json({
    status: "ready",
  });
});

// Create task
app.post("/tasks", authMiddleware, async (req, res) => {
  const { title } = req.body || {};

  if (typeof title !== "string" || !title.trim()) {
    return res.status(400).json({
      error: "A valid task title is required",
    });
  }

  const task = {
    id: nextId++,
    title: title.trim(),
    user: req.user,
    createdAt: new Date().toISOString(),
  };

  tasks.push(task);

  // Record business metric
  tasksCreatedTotal.inc();

  console.log(
    JSON.stringify({
      level: "info",
      event: "task_created",
      taskId: task.id,
      timestamp: new Date().toISOString(),
    })
  );

  // Notify service communication
  try {
    await axios.post(
      `${NOTIFY_URL}/notify`,
      {
        event: "task_created",
        taskId: task.id,
        title: task.title,
        user: task.user,
      },
      {
        timeout: 3000,
      }
    );

    // Record successful notification request
    notificationRequestsTotal.inc({
      outcome: "success",
    });

    console.log(
      JSON.stringify({
        level: "info",
        event: "notification_sent",
        taskId: task.id,
      })
    );
  } catch (error) {
    // Record failed notification request
    notificationRequestsTotal.inc({
      outcome: "failure",
    });

    console.error(
      JSON.stringify({
        level: "error",
        event: "notification_failed",
        taskId: task.id,
        error: error.message,
      })
    );
  }

  // Task creation succeeds even if Notify is unavailable
  res.status(200).json(task);
});

// Get user's tasks
app.get("/tasks", authMiddleware, (req, res) => {
  const userTasks = tasks.filter(
    (task) => task.user === req.user
  );

  res.status(200).json(userTasks);
});

// Start server
const server = app.listen(PORT, "0.0.0.0", () => {
  console.log(`Task Service running on port ${PORT}`);
});

// Graceful shutdown
function shutdown(signal) {
  console.log(`${signal} received. Shutting down...`);

  server.close(() => {
    console.log("Task Service stopped.");
    process.exit(0);
  });

  setTimeout(() => {
    process.exit(1);
  }, 10000).unref();
}

process.on("SIGTERM", () => shutdown("SIGTERM"));
process.on("SIGINT", () => shutdown("SIGINT"));
