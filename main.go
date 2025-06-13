package main

import (
	"context"
	"errors"
	"flag"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
	"log"
	"path/filepath"
	"strings"
)

type mcpInput struct {
	ClusterName string `json:"cluster-name"`
}

func main() {
	sseMode := flag.Bool("sse", false, "Enable SSE mode")
	flag.Parse()

	// create the server
	mcpServer := server.NewMCPServer(
		"Cluster Search",
		"1.0.0",
	)
	// create a tool
	tool := mcp.NewTool("cluster-search",
		mcp.WithDescription("Search for clusters componets"),
		mcp.WithString("cluster-name", mcp.Required(),
			mcp.Description("Name of the cluster to search for"),
		),
		mcp.WithString("pod-name", mcp.Required(), mcp.Description("Name of the pod to search for")),
		mcp.WithString("pod-namespace", mcp.Required(), mcp.Description("Namespace of the pod to search for")),
	)
	// Add the handler
	mcpServer.AddTool(tool, clusterSearchHandler)
	if *sseMode {
		// Create and start SSE server
		sseServer := server.NewSSEServer(mcpServer, server.WithBaseURL("http://localhost:8080"))
		log.Printf("Starting SSE server on localhost:8080")
		if err := sseServer.Start(":8080"); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	} else {
		// Run as stdio server
		if err := server.ServeStdio(mcpServer); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}
}
func clusterSearchHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	subject := request.GetString("cluster-name", "invalid")
	if subject == "invalid" {
		return nil, errors.New("cluster-name is required")
	}

	// Do something with the subject

	podName := request.GetString("pod-name", "invalid")
	if podName == "invalid" {
		return nil, errors.New("pod-name is required")
	}
	podNamespace := request.GetString("pod-namespace", "invalid")
	if podNamespace == "invalid" {
		return nil, errors.New("pod-namespace is required")
	}
	// Call the DescribePods function
	podStatus := DescribePods(podName, podNamespace)

	return mcp.NewToolResultText(podStatus), nil
}

func DescribePods(podName, podNamespace string) string {
	var kubeconfig *string
	if home := homedir.HomeDir(); home != "" {
		kubeconfig = flag.String("kubeconfig", filepath.Join(home, ".kube", "config"), "(optional) absolute path to the kubeconfig file")
	} else {
		kubeconfig = flag.String("kubeconfig", "", "absolute path to the kubeconfig file")
	}
	flag.Parse()

	config, err := clientcmd.BuildConfigFromFlags("", *kubeconfig)
	if err != nil {
		panic(err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return "Unable To generate Client"
	}
	pods, err := clientset.CoreV1().Pods(podNamespace).Get(context.TODO(), podName, metav1.GetOptions{})
	if err != nil {
		return "Unable to get pod"
	}
	issueList := make([]string, 0)
	for _, v := range pods.Status.ContainerStatuses {
		if v.RestartCount > 0 || v.Ready == false {
			issueList = append(issueList, v.State.String())
		}
	}
	if len(issueList) > 0 {
		issues := strings.Join(issueList, ",")
		return issues
	}
	return "Pod is running no issues observed"

}
