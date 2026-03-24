# Probation Tools                                                                                                                                                                                  
                                                                                                                                                                                                   
A command-line tool to track your GitHub contributions for probation reviews. Fetches and displays all PRs you've authored and reviewed within an organization, with optional weekly breakdowns.   
                                                                                                                                                                                                    
## Installation                                                                                                                                                                                    
                                                                                                                                                                                                   
### Prerequisites                                                                                                                                                                                  
                                                                                                                                                                                                   
- Go 1.16 or later                                                                                                                                                                                 
- GitHub personal access token with `repo` scope                        
- `GITHUB_TOKEN` environment variable
                                                                                                                                                                                                    
## Authentication                                                                                                                                                                                  
                                                                                                                                                                                                   
The tool requires a GitHub token for authentication. It will check for:                                                                                                                            
                                                                                                                                                                                                   
1. `GITHUB_TOKEN` environment variable                                                                                                                                                             
2. GitHub CLI (`gh`) config at `~/.config/gh/hosts.yml`                                                                                                                                            

## Usage

**Flags:**                                                                                                                                                                                         
                                                                                                                                                                                                   
- `--org string` - GitHub organization (default: "deliveroo")                                                                                                                                      
- `--limit int` - Maximum PRs per category (default: 500)                                                                                                                                          
- `--since string` - Only PRs merged since date (format: YYYY-MM-DD)                                                                                                                               
- `--joined string` - Date you joined the org (format: YYYY-MM-DD)                                                                                                                                 
  - If not provided, auto-detects from your earliest PR                                                                                                                                            
- `--weekly bool` - Show week-by-week breakdown (default: true)                                                                                                                                    
                                                                                                                                                                                                   
### Examples                                                                                                                                                                                       
                                                                                                                                                                                                   
**Show PRs for a different organization:**                                                                                                                                                         
```bash                                                                                                                                                                                            
go run get_my_prs.go --org mycompany                                                                                                                                                                       
```                                                                                                                                                                                                
                                                                                                                                                                                                   
**Show PRs since a specific date:**                                                                                                                                                                
```bash                                                                                                                                                                                            
go run get_my_prs.go --since 2026-01-01                                                                                                                                                                    
```                                                                                                                                                                                                
                                                                                                                                                                                                   
**Specify your join date:**                                                                                                                                                                        
```bash                                                                                                                                                                                            
go run get_my_prs.go --joined 2026-01-09                                                                                                                                                                   
```                                                                                                                                                                                                
                                                                                                                                                                                                   
**Simple list without weekly breakdown:**                                                                                                                                                          
```bash                                                                                                                                                                                            
go run get_my_prs.go --weekly=false                                                                                                                                                                        
```                                                                                                                                                                                                
                                                                                                                                                                                                   
**Limit to 100 PRs per category:**                                                                                                                                                                 
```bash                                                                                                                                                                                            
go run get_my_prs.go --limit 100                                                                                                                                                                           
```
