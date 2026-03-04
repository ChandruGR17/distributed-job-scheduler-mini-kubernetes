package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/lib/pq"
)

var db *sql.DB

type Job struct {
	ID           string
	CPU          int
	Memory       int
	Priority     int
	Status       string
	AssignedNode sql.NullString
}

func InitDB() {
	connStr := "host=localhost port=5432 user=postgres password=postgres dbname=scheduler_db sslmode=disable"

	var err error
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal(err)
	}

	err = db.Ping()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Connected to PostgreSQL successfully!")
}

func InsertJob(id string, cpu int, memory int, priority int, status string) {
	_, err := db.Exec(`
		INSERT INTO jobs (id, cpu, memory, priority, status, assigned_node)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, id, cpu, memory, priority, status, nil)

	if err != nil {
		log.Println("Insert error:", err)
		return
	}

	fmt.Println("Job inserted successfully!")
}

func GetJobs() {
	rows, err := db.Query(`
		SELECT id, cpu, memory, priority, status, assigned_node 
		FROM jobs
	`)
	if err != nil {
		log.Println("Query error:", err)
		return
	}
	defer rows.Close()

	fmt.Println("----- Jobs in Database -----")

	for rows.Next() {
		var job Job

		err := rows.Scan(
			&job.ID,
			&job.CPU,
			&job.Memory,
			&job.Priority,
			&job.Status,
			&job.AssignedNode,
		)
		if err != nil {
			log.Println("Scan error:", err)
			continue
		}

		node := "NULL"
		if job.AssignedNode.Valid {
			node = job.AssignedNode.String
		}

		fmt.Printf(
			"ID: %s | CPU: %d | Memory: %d | Priority: %d | Status: %s | Node: %s\n",
			job.ID, job.CPU, job.Memory, job.Priority, job.Status, node,
		)
	}
}

func UpdateJobStatus(id string, status string) {
	result, err := db.Exec(`
		UPDATE jobs
		SET status = $1
		WHERE id = $2
	`, status, id)

	if err != nil {
		log.Println("Update error:", err)
		return
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		log.Println("RowsAffected error:", err)
		return
	}

	if rowsAffected == 0 {
		fmt.Println("No job found with ID:", id)
		return
	}

	fmt.Println("Job status updated successfully!")
}

func ScheduleNextJob() error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	// 1️⃣ Pick highest priority pending job
	var job Job
	err = tx.QueryRow(`
		SELECT id, cpu, memory, priority, status, assigned_node
		FROM jobs
		WHERE status = 'pending'
		ORDER BY priority DESC
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`).Scan(&job.ID, &job.CPU, &job.Memory, &job.Priority, &job.Status, &job.AssignedNode)

	if err != nil {
		tx.Rollback()
		return err
	}

	// 2️⃣ Find node with enough available resources
	var nodeName string
	err = tx.QueryRow(`
		SELECT name
		FROM nodes
		WHERE available_cpu >= $1
		AND available_memory >= $2
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`, job.CPU, job.Memory).Scan(&nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	// 3️⃣ Assign job to node
	_, err = tx.Exec(`
		UPDATE jobs
		SET status = 'running', assigned_node = $1
		WHERE id = $2
	`, nodeName, job.ID)

	if err != nil {
		tx.Rollback()
		return err
	}

	// 4️⃣ Reduce node available resources
	_, err = tx.Exec(`
		UPDATE nodes
		SET available_cpu = available_cpu - $1,
		    available_memory = available_memory - $2
		WHERE name = $3
	`, job.CPU, job.Memory, nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func CompleteJob(jobID string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	var cpu, memory int
	var nodeName string

	err = tx.QueryRow(`
		SELECT cpu, memory, assigned_node
		FROM jobs
		WHERE id = $1
		FOR UPDATE
	`, jobID).Scan(&cpu, &memory, &nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	// Mark job completed
	_, err = tx.Exec(`
		UPDATE jobs
		SET status = 'completed'
		WHERE id = $1
	`, jobID)

	if err != nil {
		tx.Rollback()
		return err
	}

	// Release resources
	_, err = tx.Exec(`
		UPDATE nodes
		SET available_cpu = available_cpu + $1,
		    available_memory = available_memory + $2
		WHERE name = $3
	`, cpu, memory, nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}
func FailJob(jobID string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	var cpu, memory int
	var nodeName string

	err = tx.QueryRow(`
		SELECT cpu, memory, assigned_node
		FROM jobs
		WHERE id = $1
		FOR UPDATE
	`, jobID).Scan(&cpu, &memory, &nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	// Mark job failed
	_, err = tx.Exec(`
		UPDATE jobs
		SET status = 'failed'
		WHERE id = $1
	`, jobID)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Release resources
	_, err = tx.Exec(`
		UPDATE nodes
		SET available_cpu = available_cpu + $1,
		    available_memory = available_memory + $2
		WHERE name = $3
	`, cpu, memory, nodeName)

	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}
