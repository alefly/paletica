namespace PaleticaStudio.Core;

public static class PaletteBuilder
{
    public sealed record Cluster(Lab Lab,int Weight);
    public static List<Cluster> ClusterImage(Lab[] labs,int count,IReadOnlyList<Swatch> locked,CancellationToken token)
    {
        int step=Math.Max(1,labs.Length/60000);var samples=new List<Lab>();for(int i=0;i<labs.Length;i+=step)samples.Add(labs[i]);
        var centres=locked.Take(count).Select(s=>s.SourceLab).ToList();
        if(centres.Count==0)centres.Add(new(samples.Average(v=>v.L),samples.Average(v=>v.A),samples.Average(v=>v.B)));
        while(centres.Count<count)
        {
            token.ThrowIfCancellationRequested();double far=-1;Lab best=samples[0];
            foreach(var sample in samples){double d=double.PositiveInfinity;foreach(var c in centres)d=Math.Min(d,ColourScience.Distance(sample,c));if(d>far){far=d;best=sample;}}
            if(far<.1)break;centres.Add(best);
        }
        var weights=new int[centres.Count];
        for(int pass=0;pass<12;pass++)
        {
            token.ThrowIfCancellationRequested();var l=new double[centres.Count];var a=new double[l.Length];var b=new double[l.Length];Array.Clear(weights);
            foreach(var sample in samples){int k=Nearest(sample,centres);l[k]+=sample.L;a[k]+=sample.A;b[k]+=sample.B;weights[k]++;}
            for(int k=0;k<centres.Count;k++)if(weights[k]>0)centres[k]=new(l[k]/weights[k],a[k]/weights[k],b[k]/weights[k]);
        }
        return centres.Select((c,i)=>new Cluster(c,weights[i]*step)).Where(c=>c.Weight>0).OrderByDescending(c=>c.Weight).ToList();
    }
    public static int Nearest(Lab value,IReadOnlyList<Lab> centres)
    {
        int pick=0;double best=double.PositiveInfinity;
        for(int k=0;k<centres.Count;k++){var d=ColourScience.Distance(value,centres[k]);if(d<best){best=d;pick=k;}}
        return pick;
    }
    public static List<Swatch> Assign(List<Cluster> clusters,List<Recipe> recipes,IReadOnlyList<Swatch> locks,CancellationToken token)
    {
        if(clusters.Count<locks.Count)throw new InvalidOperationException("В изображении меньше различных цветовых групп, чем закреплённых смесей. Снимите часть закреплений.");
        recipes=recipes.ToList();
        if(locks.Count<clusters.Count)
        {
            var coarse=recipes.Select(r=>(Recipe:r,Lab:r.Lab)).ToArray();var seen=recipes.Select(r=>r.Hex).ToHashSet();
            foreach(var cluster in clusters)
            {
                token.ThrowIfCancellationRequested();
                var seeds=coarse.OrderBy(r=>PaintMixer.MatchCost(cluster.Lab,r.Lab)).GroupBy(r=>string.Join("|",r.Recipe.Pigments.Order())).Take(6).Select(g=>g.First().Recipe).ToArray();
                foreach(var recipe in PaintMixer.Refine(cluster.Lab,seeds,token))if(seen.Add(recipe.Hex))recipes.Add(recipe);
            }
        }
        foreach(var item in locks)if(!recipes.Any(r=>r.Hex==item.Hex&&r.Pigments.SequenceEqual(item.Recipe.Pigments)&&r.Portions.SequenceEqual(item.Recipe.Portions)))recipes.Add(item.Recipe);
        var labs=recipes.Select(r=>r.Lab).ToArray();var assignment=Enumerable.Repeat(-1,clusters.Count).ToArray();var fixedSlots=new HashSet<int>();
        foreach(var item in locks)
        {
            int r=recipes.FindIndex(x=>x.Hex==item.Hex&&x.Pigments.SequenceEqual(item.Recipe.Pigments)&&x.Portions.SequenceEqual(item.Recipe.Portions));if(r<0)throw new InvalidOperationException("Закреплённая смесь не подходит выбранному номеру уровня.");
            int slot=Enumerable.Range(0,clusters.Count).Where(i=>!fixedSlots.Contains(i)).MinBy(i=>ColourScience.Distance(clusters[i].Lab,item.SourceLab));
            assignment[slot]=r;fixedSlots.Add(slot);
        }
        var costs=new double[clusters.Count][];
        for(int i=0;i<clusters.Count;i++){token.ThrowIfCancellationRequested();costs[i]=labs.Select(l=>PaintMixer.MatchCost(clusters[i].Lab,l)).ToArray();}
        bool Fits(int slot,int r)
        {
            for(int j=0;j<assignment.Length;j++)if(j!=slot&&assignment[j]>=0&&ColourScience.DeltaE(labs[r],labs[assignment[j]])<=3.00001)return false;
            return true;
        }
        for(int i=0;i<clusters.Count;i++)if(assignment[i]<0)
        {
            token.ThrowIfCancellationRequested();var choices=Enumerable.Range(0,recipes.Count).OrderBy(r=>costs[i][r]);
            assignment[i]=choices.FirstOrDefault(r=>Fits(i,r),-1);
            if(assignment[i]<0)throw new InvalidOperationException("В таблицах не хватает различимых смесей для этой палитры. Уменьшите число цветов или импортируйте дополнительные рецепты.");
        }
        // Joint refinement: local alternatives plus global swaps, respecting spacing and locks.
        for(int pass=0;pass<4;pass++)
        {
            token.ThrowIfCancellationRequested();bool changed=false;
            for(int i=0;i<clusters.Count;i++)if(!fixedSlots.Contains(i))
            {
                foreach(int r in Enumerable.Range(0,recipes.Count).OrderBy(r=>costs[i][r]).Take(40))if(costs[i][r]+.01<costs[i][assignment[i]]&&Fits(i,r)){assignment[i]=r;changed=true;break;}
            }
            for(int i=0;i<clusters.Count;i++)for(int j=i+1;j<clusters.Count;j++)if(!fixedSlots.Contains(i)&&!fixedSlots.Contains(j))
            {
                var w1=Math.Sqrt(clusters[i].Weight);var w2=Math.Sqrt(clusters[j].Weight);
                double before=w1*costs[i][assignment[i]]+w2*costs[j][assignment[j]],after=w1*costs[i][assignment[j]]+w2*costs[j][assignment[i]];
                if(after+.01<before){(assignment[i],assignment[j])=(assignment[j],assignment[i]);changed=true;}
            }
            if(!changed)break;
        }
        return clusters.Select((c,i)=>new Swatch{Id=$"s{i+1:00}",Recipe=recipes[assignment[i]],SourceLab=c.Lab,DesiredHex=recipes[assignment[i]].Hex,PixelCount=c.Weight,Locked=fixedSlots.Contains(i)}).ToList();
    }
}
