package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	InitDB()
	defer db.Close()

	r := gin.Default()

	// Create Job
	r.POST("/jobs", func(c *gin.Context) {
		var job Job
		if err := c.BindJSON(&job); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		InsertJob(job.ID, job.CPU, job.Memory, job.Priority, "pending")
		c.JSON(http.StatusOK, gin.H{"message": "Job created"})
	})

	// Schedule highest priority pending job
	r.POST("/schedule", func(c *gin.Context) {
		err := ScheduleNextJob()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Job scheduled"})
	})

	// Complete job
	r.POST("/complete/:id", func(c *gin.Context) {
		id := c.Param("id")
		err := CompleteJob(id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Job completed"})
	})

	// Fail job
	r.POST("/fail/:id", func(c *gin.Context) {
		id := c.Param("id")
		err := FailJob(id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "Job failed"})
	})

	r.Run(":8080")
}
