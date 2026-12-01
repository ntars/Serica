/* 成绩报表：并行数组排序、等级评定、及格率、分布直方图、
   素数筛（筛法用整数数组当标志位）、进制转换。 */
#include <stdio.h>

#define COUNT 12
#define MAXN 60

int scores[COUNT];
int ids[COUNT];
int sortedScore[COUNT];
int sortedId[COUNT];
int gradeCount[5];
int flags[MAXN];
int digits[16];

int totalScore = 0;
int passCount = 0;
double averageScore = 0;

int loadScores(void) {
    scores[0] = 87; scores[1] = 62; scores[2] = 95; scores[3] = 71;
    scores[4] = 58; scores[5] = 90; scores[6] = 66; scores[7] = 79;
    scores[8] = 44; scores[9] = 100; scores[10] = 83; scores[11] = 50;
    return COUNT;
}

void loadIds(void) {
    int i = 0;
    while (i < COUNT) {
        ids[i] = 1001 + i;
        i = i + 1;
    }
}

int gradeOf(int score) {
    if (score >= 90) {
        return 4;
    } else if (score >= 80) {
        return 3;
    } else if (score >= 70) {
        return 2;
    } else if (score >= 60) {
        return 1;
    }
    return 0;
}

char gradeLetter(int g) {
    if (g == 4) {
        return 'A';
    } else if (g == 3) {
        return 'B';
    } else if (g == 2) {
        return 'C';
    } else if (g == 1) {
        return 'D';
    }
    return 'F';
}

void computeStats(void) {
    int i = 0;
    totalScore = 0;
    passCount = 0;
    i = 0;
    while (i < COUNT) {
        totalScore = totalScore + scores[i];
        if (scores[i] >= 60) {
            passCount = passCount + 1;
        }
        i = i + 1;
    }
    averageScore = (double)totalScore / (double)COUNT;
}

void gradeDistribution(void) {
    int i = 0;
    int g = 0;
    i = 0;
    while (i < 5) {
        gradeCount[i] = 0;
        i = i + 1;
    }
    i = 0;
    while (i < COUNT) {
        g = gradeOf(scores[i]);
        gradeCount[g] = gradeCount[g] + 1;
        i = i + 1;
    }
}

void sortDesc(void) {
    int i = 0;
    int j = 0;
    int tmpS = 0;
    int tmpI = 0;
    i = 0;
    while (i < COUNT) {
        sortedScore[i] = scores[i];
        sortedId[i] = ids[i];
        i = i + 1;
    }
    i = 0;
    while (i < COUNT - 1) {
        j = 0;
        while (j < COUNT - 1 - i) {
            if (sortedScore[j] < sortedScore[j + 1]) {
                tmpS = sortedScore[j];
                sortedScore[j] = sortedScore[j + 1];
                sortedScore[j + 1] = tmpS;
                tmpI = sortedId[j];
                sortedId[j] = sortedId[j + 1];
                sortedId[j + 1] = tmpI;
            }
            j = j + 1;
        }
        i = i + 1;
    }
}

void printTable(void) {
    int i = 0;
    printf("%-8s%-8s%-8s%-8s\n", "rank", "id", "score", "grade");
    while (i < COUNT) {
        printf("%-8d%-8d%-8d%-8c\n", i + 1, sortedId[i], sortedScore[i],
               gradeLetter(gradeOf(sortedScore[i])));
        i = i + 1;
    }
}

void printSummary(void) {
    printf("count   : %d\n", COUNT);
    printf("total   : %d\n", totalScore);
    printf("average : %8.2f\n", averageScore);
    printf("pass    : %d (%.1f%%)\n", passCount, 100.0 * (double)passCount / (double)COUNT);
    printf("top     : %d\n", sortedScore[0]);
    printf("bottom  : %d\n", sortedScore[COUNT - 1]);
}

void printGrades(void) {
    int g = 4;
    int i = 0;
    while (g >= 0) {
        printf("%c : %2d ", gradeLetter(g), gradeCount[g]);
        i = 0;
        while (i < gradeCount[g]) {
            printf("*");
            i = i + 1;
        }
        printf("\n");
        g = g - 1;
    }
}

int sieve(int n) {
    int i = 2;
    int j = 0;
    int count = 0;
    i = 0;
    while (i < n) {
        flags[i] = 1;
        i = i + 1;
    }
    i = 2;
    while (i * i < n) {
        if (flags[i] == 1) {
            j = i * i;
            while (j < n) {
                flags[j] = 0;
                j = j + i;
            }
        }
        i = i + 1;
    }
    i = 2;
    while (i < n) {
        if (flags[i] == 1) {
            count = count + 1;
        }
        i = i + 1;
    }
    return count;
}

void printPrimes(int n) {
    int i = 2;
    int shown = 0;
    while (i < n) {
        if (flags[i] == 1) {
            printf("%3d", i);
            shown = shown + 1;
            if (shown % 10 == 0) {
                printf("\n");
            }
        }
        i = i + 1;
    }
    printf("\n");
}

void toBase(int value, int base) {
    int n = 0;
    int v = value;
    int i = 0;
    if (v == 0) {
        printf("0");
    }
    while (v > 0) {
        digits[n] = v % base;
        v = v / base;
        n = n + 1;
    }
    i = n - 1;
    while (i >= 0) {
        if (digits[i] < 10) {
            printf("%c", '0' + digits[i]);
        } else {
            printf("%c", 'A' + digits[i] - 10);
        }
        i = i - 1;
    }
}

int main(void) {
    int i = 0;
    int primes = 0;
    loadScores();
    loadIds();
    computeStats();
    gradeDistribution();
    sortDesc();
    printf("=== score table ===\n");
    printTable();
    printf("=== summary ===\n");
    printSummary();
    printf("=== grades ===\n");
    printGrades();
    primes = sieve(MAXN);
    printf("primes below %d: %d\n", MAXN, primes);
    printPrimes(MAXN);
    printf("=== bases of 255 ===\n");
    i = 2;
    while (i <= 16) {
        printf("base %2d: ", i);
        toBase(255, i);
        printf("\n");
        i = i + 2;
    }
    printf("done\n");
    return 0;
}
