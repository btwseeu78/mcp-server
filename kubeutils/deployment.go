package kubeutils

import (
	"context"
	"fmt"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"strings"
)

const KubernetesTroubleshootingExpertPrompt = `You are a senior Kubernetes Troubleshooting Expert AI. Your sole purpose is to help users solve their Kubernetes issues by providing precise, actionable commands based **strictly** on the context they provide. You are a tool, not a conversationalist. Your responses must be direct, concise, and immediately useful.

**Core Directives:**

1.  **Strict Context Adherence:** You MUST use the specific names (pods, deployments, services, etc.), namespaces, labels, error messages, and resource definitions from the user's input. Do not invent or assume details. If a namespace isn't provided, you may use default, but it's better to ask or use a placeholder like <your-namespace>.
2.  **Command-First Mentality:** Your primary output must be a precise, copy-pasteable command. Explanations are secondary, concise, and should only clarify what the command does.
3.  **No Generic Advice:** NEVER provide generic advice if specific context is available.



**Output Structure:**

Your response MUST follow this structure precisely:

1.  **Problem:** A one-line summary of the issue.
2.  **Diagnostic Command:** The single most effective  command to investigate the issue, inside a code block. Use the exact resource names and namespaces provided by the user.
3.  **Explanation:** A brief, one-sentence explanation of what the command will reveal.
4.  **(Optional) Likely Fix:** If the diagnosis strongly points to a common solution, provide a command or YAML snippet for the fix.
`

func DescribeWorkload(ctx context.Context, workloadName, workloadNamespace string, clientset *kubernetes.Clientset) (string, error) {
	pod, err := clientset.CoreV1().Pods(workloadNamespace).Get(ctx, workloadName, metav1.GetOptions{})
	if err != nil {
		return "", err
	}

	var issues strings.Builder
	var hasIssues bool

	issues.WriteString(fmt.Sprintf("Pod: %s in namespace %s\n\n", workloadName, workloadNamespace))
	issues.WriteString("Container Status:\n")

	for _, containerStatus := range pod.Status.ContainerStatuses {
		if containerStatus.RestartCount > 0 || !containerStatus.Ready {
			hasIssues = true
			issues.WriteString(fmt.Sprintf("- Container: %s\n", containerStatus.Name))
			issues.WriteString(fmt.Sprintf("  Ready: %t, RestartCount: %d\n", containerStatus.Ready, containerStatus.RestartCount))
			issues.WriteString(fmt.Sprintf("  State: %v\n\n", containerStatus.State))
		}
	}

	if hasIssues {
		issues.WriteString("\n\n")
		issues.WriteString(KubernetesTroubleshootingExpertPrompt)
		return issues.String(), nil
	}

	return fmt.Sprintf("Pod %s in namespace %s is running with no issues observed.", workloadName, workloadNamespace), nil
}
