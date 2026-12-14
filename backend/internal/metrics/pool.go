package metrics

import "github.com/prometheus/client_golang/prometheus"

// PoolStats is the part of *pgxpool.Stat the pool collector reads.
type PoolStats interface {
	AcquiredConns() int32
	IdleConns() int32
	TotalConns() int32
	MaxConns() int32
}

var (
	poolAcquiredDesc = prometheus.NewDesc("mycloud_db_pool_acquired_connections", "Connections in use.", nil, nil)
	poolIdleDesc     = prometheus.NewDesc("mycloud_db_pool_idle_connections", "Idle connections.", nil, nil)
	poolTotalDesc    = prometheus.NewDesc("mycloud_db_pool_total_connections", "Open connections.", nil, nil)
	poolMaxDesc      = prometheus.NewDesc("mycloud_db_pool_max_connections", "Pool size limit.", nil, nil)
)

// poolCollector reads the pool statistics once per scrape.
type poolCollector struct {
	stat func() PoolStats
}

// Describe sends the four pool metric descriptions.
func (c poolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- poolAcquiredDesc
	ch <- poolIdleDesc
	ch <- poolTotalDesc
	ch <- poolMaxDesc
}

// Collect sends the current pool numbers.
func (c poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.stat()
	ch <- prometheus.MustNewConstMetric(poolAcquiredDesc, prometheus.GaugeValue, float64(s.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(poolIdleDesc, prometheus.GaugeValue, float64(s.IdleConns()))
	ch <- prometheus.MustNewConstMetric(poolTotalDesc, prometheus.GaugeValue, float64(s.TotalConns()))
	ch <- prometheus.MustNewConstMetric(poolMaxDesc, prometheus.GaugeValue, float64(s.MaxConns()))
}

// WatchPool exports the connection pool numbers, e.g. WatchPool(func() PoolStats { return pool.Stat() }).
func (r *Registry) WatchPool(stat func() PoolStats) {
	r.reg.MustRegister(poolCollector{stat: stat})
}
