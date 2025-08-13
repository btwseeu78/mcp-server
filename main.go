package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"mcp-server/kubeutils"
	"path/filepath"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

func main() {
	var kubeconfig *string
	if home := homedir.HomeDir(); home != "" {
		kubeconfig = flag.String("kubeconfig", filepath.Join(home, ".kube", "config"), "(optional) absolute path to the kubeconfig file")
	} else {
		kubeconfig = flag.String("kubeconfig", "", "absolute path to the kubeconfig file")
	}
	sseMode := flag.Bool("sse", true, "Enable SSE mode (default true)")
	flag.Parse()

	config, err := clientcmd.BuildConfigFromFlags("", *kubeconfig)
	if err != nil {
		log.Fatalf("Failed to build kubeconfig: %v", err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		log.Fatalf("Failed to create kubernetes clientset: %v", err)
	}
	log.Println("Successfully connected to Kubernetes cluster.")

	mcpServer := server.NewMCPServer("Cluster Health Checker", "1.0.0",
		server.WithToolCapabilities(true),
		server.WithLogging(),
		server.WithResourceCapabilities(true, true),
		server.WithRecovery(),
	)
	tool := mcp.NewTool("workload-search",
		mcp.WithDescription("Search for Kubernetes Deployment/Statefulset status and stream the results"),
		mcp.WithString("cluster-name", mcp.Required(), mcp.Description("Name of the k8s context/cluster to use")),
		mcp.WithString("deployment-name", mcp.Required(), mcp.Description("Name of the pod to search for")),
		mcp.WithString("deployment-namespace", mcp.Required(), mcp.Description("Namespace of the pod to search for")),
	)

	handlerWithDeps := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return WorkloadHandler(ctx, request, clientset)
	}
	mcpServer.AddTool(tool, handlerWithDeps)
	if *sseMode {
		sseServer := server.NewSSEServer(mcpServer)
		log.Printf("Starting SSE server on localhost:8080")
		if err := sseServer.Start(":9080"); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	} else {
		log.Println("Starting server in stdio mode.")
		if err := server.ServeStdio(mcpServer); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}
}

func WorkloadHandler(ctx context.Context, request mcp.CallToolRequest, clientset *kubernetes.Clientset) (*mcp.CallToolResult, error) {
	// Use a timeout context for kubernetes operations
	opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Extract parameters once with default empty string for cleaner code
	workloadName := request.GetString("deployment-name", "")
	workloadNamespace := request.GetString("deployment-namespace", "")
	clusterName := request.GetString("cluster-name", "")

	// Validate all required parameters together
	if workloadName == "" || workloadNamespace == "" || clusterName == "" {
		// Create a descriptive error message for all missing parameters
		var missingParams []string
		if clusterName == "" {
			missingParams = append(missingParams, "cluster-name")
		}
		if workloadName == "" {
			missingParams = append(missingParams, "pod-name")
		}
		if workloadNamespace == "" {
			missingParams = append(missingParams, "pod-namespace")
		}

		return nil, fmt.Errorf("missing required parameters: %s", strings.Join(missingParams, ", "))
	}

	// Use a channel to get results asynchronously with timeout
	resultCh := make(chan string, 1)
	errCh := make(chan error, 1)

	go func() {
		result, err := kubeutils.DescribeWorkload(opCtx, workloadName, workloadNamespace, clientset)
		if err != nil {
			errCh <- fmt.Errorf("failed to describe pods: %w", err)
			return
		}
		resultCh <- result
	}()

	// Wait for the result or timeout
	select {
	case err := <-errCh:
		return mcp.NewToolResultErrorFromErr("Unable to find", err), nil
	case result := <-resultCh:
		return mcp.NewToolResultText(result), nil
	case <-opCtx.Done():
		return nil, fmt.Errorf("operation timed out after 10 seconds: %w", opCtx.Err())
	}
}
